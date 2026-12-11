package service

import (
	"cmp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Project is a project as the searches see it: its chats are narrowed by it,
// and a workspace search hit shows it.
type Project = projectservice.Meta

// WorkspaceSearchSelection narrows a search to chats whose facets have a
// selected value and whose last message (or creation, by DateField) falls
// between From and To.
type WorkspaceSearchSelection struct {
	Facets    map[string][]string `json:"facets"`
	DateField string              `json:"dateField"`
	From      *int64              `json:"from"`
	To        *int64              `json:"to"`
}

// WorkspaceSearchQuery searches the chats' titles, projects, paths, skills,
// and models, sorted by Sort, optionally counting each facet's values.
type WorkspaceSearchQuery struct {
	WorkspaceSearchSelection
	Query      string `json:"query"`
	Sort       string `json:"sort"`
	WithCounts bool   `json:"withCounts"`
}

// WorkspaceSearchHit is a chat that matches, with its project, score, and
// the matched spans of its title.
type WorkspaceSearchHit struct {
	Chat         Meta                 `json:"chat"`
	Project      *projectservice.Meta `json:"project"`
	Score        float64              `json:"score"`
	TitleSpans   []TextSpan           `json:"titleSpans"`
	MatchedField string               `json:"matchedField"`
}

// WorkspaceSearchResult is the matching chats, the count of each facet's
// values, and the values each facet offers.
type WorkspaceSearchResult struct {
	Hits        []WorkspaceSearchHit      `json:"hits"`
	Counts      map[string]map[string]int `json:"counts"`
	FacetValues map[string][]string       `json:"facetValues"`
	Counted     bool                      `json:"counted"`
	Total       int                       `json:"total"`
}

// Validate refuses a query over 512 characters, an unknown sort, or an
// invalid selection.
func (q WorkspaceSearchQuery) Validate() error {
	if utf8.RuneCountInString(q.Query) > 512 {
		return chat.ErrInvalidSearch
	}
	switch q.Sort {
	case "", "relevance", "recent", "oldest", "title":
		return q.WorkspaceSearchSelection.Validate()
	default:
		return chat.ErrInvalidWorkspaceSearch
	}
}

// SearchWorkspace matches and sorts the caller's visible chats.
func SearchWorkspace(metas []Meta, projects []projectservice.Meta, q WorkspaceSearchQuery, now time.Time) WorkspaceSearchResult {
	result := WorkspaceSearchResult{
		Hits: []WorkspaceSearchHit{}, Counts: newWorkspaceFacetCounts(),
		Counted: q.WithCounts, Total: len(metas),
	}
	index := workspaceProjectsByID(projects)
	tokens := workspaceSearchTokens(q.Query)
	for _, meta := range metas {
		if !q.includesDate(meta) {
			continue
		}
		p := index[meta.ProjectID]
		skills := workspaceSkillNames(meta)
		hit, matched := scoreWorkspaceChat(meta, p, skills, tokens)
		if !matched {
			continue
		}
		values := workspaceFacetValues(meta, p, skills)
		mask := values.matchMask(q.WorkspaceSearchSelection)
		if q.WithCounts {
			values.countMatches(result.Counts, mask)
		}
		if mask == chat.AllWorkspaceFacets {
			const window = int64((30 * 24 * time.Hour) / time.Millisecond)
			age := max(0, now.UnixMilli()-meta.LastMessageAt)
			hit.Score += 18 * (1 - float64(min(age, window))/float64(window))
			result.Hits = append(result.Hits, hit)
		}
	}

	result.FacetValues = workspaceFacetOptions(q.Facets, result.Counts)

	titles := collate.New(language.Und)
	slices.SortStableFunc(result.Hits, func(a, b WorkspaceSearchHit) int {
		switch q.Sort {
		case "oldest":
			return cmp.Compare(a.Chat.LastMessageAt, b.Chat.LastMessageAt)
		case "title":
			return titles.CompareString(a.Chat.Title, b.Chat.Title)
		case "", "relevance":
			if len(tokens) > 0 && a.Score != b.Score {
				return cmp.Compare(b.Score, a.Score)
			}
		}
		return cmp.Compare(b.Chat.LastMessageAt, a.Chat.LastMessageAt)
	})
	return result
}

// Validate refuses an unknown date field or facet.
func (selection WorkspaceSearchSelection) Validate() error {
	switch selection.DateField {
	case "", "lastMessageAt", "createdAt":
	default:
		return chat.ErrInvalidWorkspaceSearch
	}
	facets := workspaceFacets()
	for id := range selection.Facets {
		if !slices.Contains(facets[:], id) {
			return chat.ErrInvalidWorkspaceSearch
		}
	}
	return nil
}

// includesDate reports whether the chat's date falls in the selection.
func (s WorkspaceSearchSelection) includesDate(meta Meta) bool {
	at := meta.LastMessageAt
	if s.DateField == "createdAt" {
		at = meta.CreatedAt
	}
	return (s.From == nil || at >= *s.From) && (s.To == nil || at <= *s.To)
}
