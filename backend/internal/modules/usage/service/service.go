// Package service is the usage module's business logic: the token and cost
// ledger with one append-only record per completed agent run, the price table
// used to estimate cost when a provider does not report one, and the
// aggregations the Usage page renders.
//
// The module's constants and errors are in the usage package one folder up.
// Code outside the module imports this package as usageservice.
package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage/storage"
)

// Service turns completed runs into ledger records and answers aggregation
// queries over them.
type Service struct {
	repo     Repository
	projects ProjectDirectory
	chats    ChatDirectory
}

// Repository is the ledger's persistence port. Implementations own the
// monthly file layout; the service only asks for records in a time window.
// storage.Store implements it.
type Repository interface {
	// Append adds one record to the file for its month.
	Append(ctx context.Context, record usage.Record) error
	// Scan visits every stored record whose timestamp falls in [from, to],
	// oldest month first. A non-positive bound is unbounded on that side, so
	// Scan(ctx, 0, 0, ...) walks the whole ledger. A false return from visit
	// stops the scan.
	Scan(ctx context.Context, from, to int64, visit func(usage.Record) bool) error
	// ReplaceAll rewrites the ledger from scratch and reports the month keys
	// it wrote. Months with no records are removed.
	ReplaceAll(ctx context.Context, records []usage.Record) ([]string, error)
	// Prices reads the editable price table, seeding it on first use.
	Prices(ctx context.Context) (usage.PriceTable, error)
	// SetPrices replaces the editable price table.
	SetPrices(ctx context.Context, table usage.PriceTable) (usage.PriceTable, error)
}

// ProjectDirectory resolves project names and per-caller visibility.
type ProjectDirectory interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	ListVisible(ctx context.Context, email string, isAdmin bool) ([]project.Meta, error)
}

// ChatDirectory is what a rebuild reads: every chat's metadata and its
// persisted event log.
type ChatDirectory interface {
	List(ctx context.Context) ([]chat.Meta, error)
	ReadEvents(ctx context.Context, id chat.ID) ([]chat.Event, error)
}

var _ Repository = (*storage.Store)(nil)

// StoreWrapper decorates the ledger a Service opens, for a caller that must
// restrict or observe its writes without reaching the store itself.
type StoreWrapper func(Repository) Repository

// Open returns a Service over the usage ledger in dataDir, naming projects
// through projects and reading chats through chats. wrappers, applied in
// order, decorate the ledger. The wiring calls it; tests use New.
func Open(dataDir string, projects ProjectDirectory, chats ChatDirectory, wrappers ...StoreWrapper) (*Service, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, err
	}
	var ledger Repository = store
	for _, wrap := range wrappers {
		ledger = wrap(ledger)
	}
	return New(ledger, projects, chats), nil
}

// New returns a Service that keeps the ledger in repo, names projects through
// projects, and rebuilds from chats. projects and chats may be nil.
func New(repo Repository, projects ProjectDirectory, chats ChatDirectory) *Service {
	return &Service{repo: repo, projects: projects, chats: chats}
}

// RecordRun appends one completed run to the ledger. It never fails a run:
// persistence problems are logged and swallowed, because losing a usage line
// must not lose the user's turn.
func (s *Service) RecordRun(ctx context.Context, event RunEvent) {
	if s == nil || s.repo == nil {
		return
	}
	record, ok := s.recordFromRun(ctx, event)
	if !ok {
		return
	}
	if err := s.repo.Append(ctx, record); err != nil {
		log.Printf("usage: append record for chat %s: %v", record.ChatID, err)
	}
}

// Prices returns the editable price table to an administrator.
func (s *Service) Prices(ctx context.Context, caller coreaccess.Caller) (usage.PriceTable, error) {
	if err := requireAdmin(caller); err != nil {
		return usage.PriceTable{}, err
	}
	if s == nil || s.repo == nil {
		return usage.PriceTable{}, usage.ErrUnavailable
	}
	return s.repo.Prices(ctx)
}

// SetPrices replaces the editable price table after normalizing it. Only an
// administrator may change it.
func (s *Service) SetPrices(ctx context.Context, caller coreaccess.Caller, table usage.PriceTable) (usage.PriceTable, error) {
	if err := requireAdmin(caller); err != nil {
		return usage.PriceTable{}, err
	}
	if s == nil || s.repo == nil {
		return usage.PriceTable{}, usage.ErrUnavailable
	}
	normalized, err := table.Normalize()
	if err != nil {
		return usage.PriceTable{}, err
	}
	normalized.UpdatedAt = time.Now().UnixMilli()
	return s.repo.SetPrices(ctx, normalized)
}

// Summary aggregates the caller's visible records over a time window. An
// unknown or empty grouping falls back to grouping by project.
func (s *Service) Summary(ctx context.Context, caller coreaccess.Caller, query Query) (Summary, error) {
	if s == nil || s.repo == nil {
		return Summary{}, usage.ErrUnavailable
	}
	from, to, err := normalizeWindow(query.From, query.To)
	if err != nil {
		return Summary{}, err
	}
	scope, err := s.scopeFor(ctx, caller)
	if err != nil {
		return Summary{}, err
	}
	if query.ProjectID != "" && !scope.allowsProject(query.ProjectID) {
		return Summary{}, usage.ErrForbidden
	}

	groupBy := normalizeGroupBy(string(query.GroupBy))
	summary := Summary{From: from, To: to, GroupBy: groupBy}
	groups := map[string]*Group{}
	days := map[string]*DayPoint{}
	projects := map[string]struct{}{}

	err = s.repo.Scan(ctx, from, to, func(record usage.Record) bool {
		if !scope.allows(record) || !matchesFilter(record, query.ProjectID, query.ChatID) {
			return true
		}
		summary.Totals.add(record)
		if record.ProjectID != "" {
			projects[record.ProjectID] = struct{}{}
		}

		if groupBy != usage.GroupByChat || record.ChatID != "" {
			key, label := groupKey(record, groupBy)
			group, ok := groups[key]
			if !ok {
				group = &Group{Key: key, Label: label}
				groups[key] = group
			}
			group.Totals.add(record)
		}

		day := dayKey(record.At)
		point, ok := days[day]
		if !ok {
			point = &DayPoint{Day: day}
			days[day] = point
		}
		point.TotalTokens += record.TotalTokens()
		point.Runs++
		if record.CostUSD != nil {
			point.CostUSD += *record.CostUSD
		}
		return true
	})
	if err != nil {
		return Summary{}, err
	}

	summary.Projects = len(projects)
	summary.Groups = sortedGroups(groups)
	summary.Daily = fillDays(days, from, to)
	return summary, nil
}

// ProjectSummary is the per-project quick total used by the project page,
// grouped by model.
func (s *Service) ProjectSummary(ctx context.Context, caller coreaccess.Caller, projectID string, from, to int64) (Summary, error) {
	return s.Summary(ctx, caller, Query{
		From:      from,
		To:        to,
		GroupBy:   usage.GroupByModel,
		ProjectID: projectID,
	})
}

// Records pages the caller's visible records newest-first. The cursor is the
// number of records already returned within the same window and filter. The
// page's Records is never nil, so it encodes as [] rather than null.
func (s *Service) Records(ctx context.Context, caller coreaccess.Caller, query RecordQuery) (RecordPage, error) {
	if s == nil || s.repo == nil {
		return RecordPage{}, usage.ErrUnavailable
	}
	from, to, err := normalizeWindow(query.From, query.To)
	if err != nil {
		return RecordPage{}, err
	}
	scope, err := s.scopeFor(ctx, caller)
	if err != nil {
		return RecordPage{}, err
	}
	if query.ProjectID != "" && !scope.allowsProject(query.ProjectID) {
		return RecordPage{}, usage.ErrForbidden
	}

	limit := query.Limit
	if limit <= 0 {
		limit = usage.DefaultRecordLimit
	}
	if limit > usage.MaxRecordLimit {
		limit = usage.MaxRecordLimit
	}
	offset := 0
	if query.Cursor != "" {
		parsed, convErr := strconv.Atoi(query.Cursor)
		if convErr != nil || parsed < 0 {
			return RecordPage{}, usage.ErrInvalidTime
		}
		offset = parsed
	}

	matched := make([]usage.Record, 0, limit)
	err = s.repo.Scan(ctx, from, to, func(record usage.Record) bool {
		if !scope.allows(record) || !matchesFilter(record, query.ProjectID, query.ChatID) {
			return true
		}
		matched = append(matched, record)
		return true
	})
	if err != nil {
		return RecordPage{}, err
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].At > matched[j].At })

	if offset >= len(matched) {
		return RecordPage{Records: []usage.Record{}}, nil
	}
	end := offset + limit
	if end > len(matched) {
		end = len(matched)
	}
	page := RecordPage{Records: matched[offset:end]}
	if end < len(matched) {
		page.NextCursor = strconv.Itoa(end)
	}
	return page, nil
}

// Rebuild re-derives the whole ledger from the persisted chat event logs and
// replaces the monthly files with the result.
//
// It is idempotent: a run is keyed by (chatId, event timestamp), which is the
// same pair a live record carries, so re-running produces byte-identical
// files. New events carry the acting user and turn identity. Legacy attribution
// is carried over from the current ledger where available; an unknown actor
// is never inferred from the chat's current viewer or project owner. Only an
// administrator may rebuild.
func (s *Service) Rebuild(ctx context.Context, caller coreaccess.Caller) (RebuildResult, error) {
	if err := requireAdmin(caller); err != nil {
		return RebuildResult{}, err
	}
	if s == nil || s.repo == nil {
		return RebuildResult{}, usage.ErrUnavailable
	}
	if s.chats == nil {
		return RebuildResult{}, errors.New("usage rebuild needs a chat directory")
	}

	existing, private, err := s.existingByKey(ctx)
	if err != nil {
		return RebuildResult{}, err
	}
	prices, err := s.repo.Prices(ctx)
	if err != nil {
		return RebuildResult{}, err
	}
	chats, err := s.chats.List(ctx)
	if err != nil {
		return RebuildResult{}, err
	}

	slugs := s.projectSlugs(ctx)
	result := RebuildResult{}
	// Private runs have no public transcript. Preserve their accounting when
	// rebuilding the public ledger without opening either app database.
	records := private
	for _, meta := range chats {
		if err := ctx.Err(); err != nil {
			return RebuildResult{}, err
		}
		result.Chats++
		events, err := s.chats.ReadEvents(ctx, meta.ID)
		if err != nil {
			return RebuildResult{}, fmt.Errorf("read events for chat %s: %w", meta.ID, err)
		}
		for _, event := range events {
			prior, found := existing[recordKey(string(meta.ID), event.T)]
			// Live ledger records carry provider/model attribution that old chat
			// events did not persist. Prefer it before interpreting legacy usage.
			effectiveChat := meta
			if found {
				if event.Provider == "" && prior.Provider != "" {
					event.Provider = chat.Provider(prior.Provider)
				}
				if prior.Model != "" {
					effectiveChat.Model = prior.Model
				}
			}
			record, ok := recordFromChatEvent(effectiveChat, event, slugs, prices)
			if !ok {
				continue
			}
			if found {
				if event.TurnID == "" {
					record.RunID = prior.RunID
				}
				if record.UserEmail == "" {
					record.UserEmail = prior.UserEmail
				}
				if record.ApplicationID == "" {
					record.ApplicationID = prior.ApplicationID
				}
				if record.ApplicationID == prior.ApplicationID && record.ApplicationRequestID == "" {
					record.ApplicationRequestID = prior.ApplicationRequestID
				}
				// Preserve legacy scheduled attribution only without an application
				// origin. Older versions incorrectly marked every application turn
				// scheduled; persisted application identity repairs that on rebuild.
				if record.ApplicationID == "" {
					record.Scheduled = record.Scheduled || prior.Scheduled
				} else {
					record.Scheduled = false
				}
				if event.UserEmail == "" && prior.UserEmail != "" {
					result.PreservedActors++
				}
			}
			records = append(records, record)
		}
	}

	sort.SliceStable(records, func(i, j int) bool {
		if records[i].At != records[j].At {
			return records[i].At < records[j].At
		}
		return records[i].ChatID < records[j].ChatID
	})
	months, err := s.repo.ReplaceAll(ctx, records)
	if err != nil {
		return RebuildResult{}, err
	}
	result.Records = len(records)
	result.Months = months
	return result, nil
}

// recordFromRun maps a completed run onto a ledger record, or reports false
// when the run names no chat.
func (s *Service) recordFromRun(ctx context.Context, event RunEvent) (usage.Record, bool) {
	if strings.TrimSpace(event.ChatID) == "" && (!event.Private || event.RunID == "") {
		return usage.Record{}, false
	}
	at := event.At
	if at <= 0 {
		at = time.Now().UnixMilli()
	}
	parsed, _ := harnessservice.ParseUsage(event.Usage)

	model := strings.TrimSpace(parsed.Model)
	if model == "" {
		model = strings.TrimSpace(event.Model)
	}
	record := usage.Record{
		At:                   at,
		ProjectID:            strings.TrimSpace(event.ProjectID),
		ChatID:               strings.TrimSpace(event.ChatID),
		RunID:                strings.TrimSpace(event.RunID),
		UserEmail:            strings.ToLower(strings.TrimSpace(event.UserEmail)),
		ApplicationID:        event.ApplicationID,
		ApplicationRequestID: event.ApplicationRequestID,
		Provider:             strings.TrimSpace(event.Provider),
		Model:                model,
		InputTokens:          parsed.InputTokens,
		OutputTokens:         parsed.OutputTokens,
		CacheReadTokens:      parsed.CacheReadTokens,
		CacheWriteTokens:     parsed.CacheWriteTokens,
		DurationMs:           parsed.DurationMs,
		Turns:                parsed.Turns,
		Scheduled:            event.Scheduled && event.ApplicationID == "",
	}
	record.ProjectSlug = s.projectSlug(ctx, record.ProjectID)
	s.applyCost(ctx, &record, parsed.CostUSD)
	return record, true
}

// applyCost prefers the provider's own price and only estimates when there
// is none. An unknown cost stays nil rather than collapsing to zero.
func (s *Service) applyCost(ctx context.Context, record *usage.Record, providerCost *float64) {
	if providerCost != nil {
		cost := *providerCost
		record.CostUSD = &cost
		record.Estimated = false
		return
	}
	prices, err := s.repo.Prices(ctx)
	if err != nil {
		log.Printf("usage: read price table: %v", err)
		return
	}
	estimate, ok := prices.Estimate(
		record.Model,
		record.InputTokens,
		record.OutputTokens,
		record.CacheReadTokens,
		record.CacheWriteTokens,
	)
	if !ok {
		return
	}
	record.CostUSD = &estimate
	record.Estimated = true
}

// projectSlug returns the project's slug, or "" when there is no project or
// it cannot be found.
func (s *Service) projectSlug(ctx context.Context, projectID string) string {
	if projectID == "" || s.projects == nil {
		return ""
	}
	meta, err := s.projects.Get(ctx, project.ID(projectID))
	if err != nil {
		return ""
	}
	return meta.Slug
}

// scopeFor builds the caller's visibility filter: everything for an
// administrator, otherwise the projects they can see and their own loose runs.
func (s *Service) scopeFor(ctx context.Context, caller coreaccess.Caller) (scope, error) {
	email := strings.ToLower(strings.TrimSpace(caller.Email))
	if caller.IsAdmin {
		return scope{isAdmin: true, email: email}, nil
	}
	out := scope{email: email, projects: map[string]struct{}{}}
	if s.projects == nil {
		return out, nil
	}
	visible, err := s.projects.ListVisible(ctx, email, false)
	if err != nil {
		return scope{}, err
	}
	for _, meta := range visible {
		out.projects[string(meta.ID)] = struct{}{}
	}
	return out, nil
}

// existingByKey indexes the current ledger so a rebuild can preserve the
// attribution only live recording knows about.
func (s *Service) existingByKey(ctx context.Context) (map[string]usage.Record, []usage.Record, error) {
	var private []usage.Record
	index := map[string]usage.Record{}
	err := s.repo.Scan(ctx, 0, 0, func(record usage.Record) bool {
		if record.ChatID == "" && record.RunID != "" {
			private = append(private, record)
			return true
		}
		index[recordKey(record.ChatID, record.At)] = record
		return true
	})
	if err != nil {
		return nil, nil, err
	}
	return index, private, nil
}

// projectSlugs maps every project ID to its slug, or returns an empty map
// when projects cannot be listed.
func (s *Service) projectSlugs(ctx context.Context) map[string]string {
	slugs := map[string]string{}
	if s.projects == nil {
		return slugs
	}
	metas, err := s.projects.ListVisible(ctx, "", true)
	if err != nil {
		return slugs
	}
	for _, meta := range metas {
		slugs[string(meta.ID)] = meta.Slug
	}
	return slugs
}
