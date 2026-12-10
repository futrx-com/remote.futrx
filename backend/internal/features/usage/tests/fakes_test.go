package tests

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
)

// fakeRepository is an in-memory ledger. Aggregation math is independent of
// the file layout, which storage_test.go tests separately.
type fakeRepository struct {
	records []service.Record
	prices  service.PriceTable
	written [][]service.Record
}

func newFakeRepository(records ...service.Record) *fakeRepository {
	table, err := service.DefaultPriceTable().Normalize()
	if err != nil {
		panic(err)
	}
	return &fakeRepository{records: records, prices: table}
}

func (r *fakeRepository) Append(_ context.Context, record service.Record) error {
	r.records = append(r.records, record)
	return nil
}

func (r *fakeRepository) Scan(_ context.Context, from, to int64, visit func(service.Record) bool) error {
	ordered := append([]service.Record(nil), r.records...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].At < ordered[j].At })
	for _, record := range ordered {
		if from > 0 && record.At < from {
			continue
		}
		if to > 0 && record.At > to {
			continue
		}
		if !visit(record) {
			return nil
		}
	}
	return nil
}

func (r *fakeRepository) ReplaceAll(_ context.Context, records []service.Record) ([]string, error) {
	r.written = append(r.written, append([]service.Record(nil), records...))
	r.records = append([]service.Record(nil), records...)
	months := map[string]struct{}{}
	for _, record := range records {
		months[service.MonthKey(record.At)] = struct{}{}
	}
	out := make([]string, 0, len(months))
	for month := range months {
		out = append(out, month)
	}
	sort.Strings(out)
	return out, nil
}

func (r *fakeRepository) Prices(context.Context) (service.PriceTable, error) { return r.prices, nil }

func (r *fakeRepository) SetPrices(_ context.Context, table service.PriceTable) (service.PriceTable, error) {
	r.prices = table
	return table, nil
}

type fakeProjects struct {
	metas   []serviceproject.Meta
	visible map[string][]string
}

func (p fakeProjects) Get(_ context.Context, id serviceproject.ID) (serviceproject.Meta, error) {
	for _, meta := range p.metas {
		if meta.ID == id {
			return meta, nil
		}
	}
	return serviceproject.Meta{}, serviceproject.ErrNotFound
}

func (p fakeProjects) ListVisible(
	_ context.Context,
	email string,
	isAdmin bool,
) ([]serviceproject.Meta, error) {
	if isAdmin {
		return p.metas, nil
	}
	allowed := p.visible[email]
	out := make([]serviceproject.Meta, 0, len(allowed))
	for _, meta := range p.metas {
		for _, id := range allowed {
			if string(meta.ID) == id {
				out = append(out, meta)
			}
		}
	}
	return out, nil
}

type fakeChats struct {
	metas  []servicechat.Meta
	events map[servicechat.ID][]servicechat.Event
}

func (c fakeChats) List(context.Context) ([]servicechat.Meta, error) { return c.metas, nil }

func (c fakeChats) ReadEvents(
	_ context.Context,
	id servicechat.ID,
) ([]servicechat.Event, error) {
	return c.events[id], nil
}

func ms(day int, hour int) int64 {
	return time.Date(2026, time.August, day, hour, 0, 0, 0, time.UTC).UnixMilli()
}

func cost(value float64) *float64 { return &value }

func testProjects() fakeProjects {
	return fakeProjects{
		metas: []serviceproject.Meta{
			{ID: "aaaa1111", Name: "Alpha", Slug: "alpha"},
			{ID: "bbbb2222", Name: "Beta", Slug: "beta"},
		},
		visible: map[string][]string{"member@example.com": {"aaaa1111"}},
	}
}

func testLedger() *fakeRepository {
	return newFakeRepository(
		service.Record{At: ms(1, 9), ProjectID: "aaaa1111", ProjectSlug: "alpha", ChatID: "c1", UserEmail: "member@example.com", Provider: "claude", Model: "claude-sonnet-4-5", InputTokens: 100, OutputTokens: 200, CostUSD: cost(0.5)},
		service.Record{At: ms(2, 9), ProjectID: "aaaa1111", ProjectSlug: "alpha", ChatID: "c1", UserEmail: "admin@example.com", Provider: "codex", Model: "gpt-5-codex", InputTokens: 10, OutputTokens: 20, CacheReadTokens: 5, CostUSD: cost(0.25), Estimated: true},
		service.Record{At: ms(3, 9), ProjectID: "bbbb2222", ProjectSlug: "beta", ChatID: "c2", UserEmail: "admin@example.com", Provider: "claude", Model: "claude-opus-4-5", InputTokens: 1, OutputTokens: 2, CostUSD: cost(1.25)},
		service.Record{At: ms(3, 10), ChatID: "c3", UserEmail: "member@example.com", Provider: "kimi", Model: "kimi-k2"},
	)
}

// recordsEqual compares two records including the pointer-valued cost.
func recordsEqual(left, right service.Record) bool {
	leftCost, rightCost := left.CostUSD, right.CostUSD
	if (leftCost == nil) != (rightCost == nil) {
		return false
	}
	if leftCost != nil && *leftCost != *rightCost {
		return false
	}
	left.CostUSD, right.CostUSD = nil, nil
	return left == right
}

// fakePrincipals answers every request as one caller, or with err when set.
type fakePrincipals struct {
	email   string
	isAdmin bool
	err     error
}

func (p fakePrincipals) EmailAndAdmin(context.Context, *http.Request) (string, bool, error) {
	return p.email, p.isAdmin, p.err
}

// itoa formats a millisecond timestamp for a query string.
func itoa(value int64) string {
	return strconv.FormatInt(value, 10)
}
