package tests

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage/service"
)

func TestSummaryAggregatesTotalsAndGroups(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	summary, err := svc.Summary(
		context.Background(),
		coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
		service.Query{From: ms(1, 0), To: ms(4, 0), GroupBy: usage.GroupByProject},
	)
	if err != nil {
		t.Fatal(err)
	}

	if summary.Totals.Runs != 4 {
		t.Fatalf("runs = %d, want 4", summary.Totals.Runs)
	}
	if summary.Totals.TotalTokens != 338 {
		t.Fatalf("tokens = %d, want 338", summary.Totals.TotalTokens)
	}
	if math.Abs(summary.Totals.CostUSD-2.0) > 1e-9 {
		t.Fatalf("cost = %v, want 2.0", summary.Totals.CostUSD)
	}
	if math.Abs(summary.Totals.EstimatedCostUSD-0.25) > 1e-9 {
		t.Fatalf("estimated cost = %v, want 0.25", summary.Totals.EstimatedCostUSD)
	}
	if summary.Totals.UnpricedRuns != 1 {
		t.Fatalf("unpriced runs = %d, want 1", summary.Totals.UnpricedRuns)
	}
	if summary.Projects != 2 {
		t.Fatalf("active projects = %d, want 2", summary.Projects)
	}

	if len(summary.Groups) != 3 {
		t.Fatalf("groups = %d, want 3 (two projects plus loose chats)", len(summary.Groups))
	}
	// Groups are ordered by cost, so Beta ($1.25) leads Alpha ($0.75).
	if summary.Groups[0].Key != "bbbb2222" || summary.Groups[0].Label != "beta" {
		t.Fatalf("first group = %+v", summary.Groups[0])
	}
	if summary.Groups[1].Key != "aaaa1111" || summary.Groups[1].Runs != 2 {
		t.Fatalf("second group = %+v", summary.Groups[1])
	}
	if summary.Groups[2].Key != "" || summary.Groups[2].Label != "No project" {
		t.Fatalf("loose-chat group = %+v", summary.Groups[2])
	}
}

func TestSummaryGroupByDimensions(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	tests := []struct {
		groupBy service.GroupBy
		want    map[string]int64
	}{
		{groupBy: usage.GroupByProvider, want: map[string]int64{"claude": 2, "codex": 1, "kimi": 1}},
		{
			groupBy: usage.GroupByModel,
			want:    map[string]int64{"claude-sonnet-4-5": 1, "gpt-5-codex": 1, "claude-opus-4-5": 1, "kimi-k2": 1},
		},
		{groupBy: usage.GroupByUser, want: map[string]int64{"member@example.com": 2, "admin@example.com": 2}},
		{groupBy: usage.GroupByDay, want: map[string]int64{"2026-08-01": 1, "2026-08-02": 1, "2026-08-03": 2}},
		{groupBy: usage.GroupByChat, want: map[string]int64{"c1": 2, "c2": 1, "c3": 1}},
	}

	for _, test := range tests {
		t.Run(string(test.groupBy), func(t *testing.T) {
			summary, err := svc.Summary(
				context.Background(),
				coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
				service.Query{From: ms(1, 0), To: ms(4, 0), GroupBy: test.groupBy},
			)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]int64{}
			for _, group := range summary.Groups {
				got[group.Key] = group.Runs
			}
			if len(got) != len(test.want) {
				t.Fatalf("groups = %v, want %v", got, test.want)
			}
			for key, runs := range test.want {
				if got[key] != runs {
					t.Fatalf("group %q runs = %d, want %d (all: %v)", key, got[key], runs, got)
				}
			}
		})
	}
}

func TestSummaryDailySeriesFillsEmptyDays(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	summary, err := svc.Summary(
		context.Background(),
		coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
		service.Query{From: ms(1, 0), To: ms(5, 0)},
	)
	if err != nil {
		t.Fatal(err)
	}
	wantDays := []string{"2026-08-01", "2026-08-02", "2026-08-03", "2026-08-04", "2026-08-05"}
	if len(summary.Daily) != len(wantDays) {
		t.Fatalf("daily points = %d, want %d", len(summary.Daily), len(wantDays))
	}
	for i, day := range wantDays {
		if summary.Daily[i].Day != day {
			t.Fatalf("daily[%d].Day = %q, want %q", i, summary.Daily[i].Day, day)
		}
	}
	if summary.Daily[2].Runs != 2 {
		t.Fatalf("Aug 3 runs = %d, want 2", summary.Daily[2].Runs)
	}
	if summary.Daily[3].Runs != 0 || summary.Daily[3].TotalTokens != 0 {
		t.Fatalf("Aug 4 should be an empty bar, got %+v", summary.Daily[3])
	}
}

func TestSummaryFiltersByMembership(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	summary, err := svc.Summary(
		context.Background(),
		coreaccess.Caller{Email: "member@example.com", IsAdmin: false},
		service.Query{From: ms(1, 0), To: ms(4, 0), GroupBy: usage.GroupByProject},
	)
	if err != nil {
		t.Fatal(err)
	}
	// The member belongs to Alpha only, and additionally sees the loose-chat
	// run attributed to their own account.
	if summary.Totals.Runs != 3 {
		t.Fatalf("runs = %d, want 3", summary.Totals.Runs)
	}
	for _, group := range summary.Groups {
		if group.Key == "bbbb2222" {
			t.Fatalf("member must not see project Beta: %+v", summary.Groups)
		}
	}
	if math.Abs(summary.Totals.CostUSD-0.75) > 1e-9 {
		t.Fatalf("cost = %v, want 0.75", summary.Totals.CostUSD)
	}
}

func TestSummaryRejectsForeignProjectFilter(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	_, err := svc.Summary(
		context.Background(),
		coreaccess.Caller{Email: "member@example.com", IsAdmin: false},
		service.Query{From: ms(1, 0), To: ms(4, 0), ProjectID: "bbbb2222"},
	)
	if err != usage.ErrForbidden {
		t.Fatalf("err = %v, want usage.ErrForbidden", err)
	}
}

func TestSummaryRejectsInvertedWindow(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	if _, err := svc.Summary(
		context.Background(),
		coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
		service.Query{From: ms(4, 0), To: ms(1, 0)},
	); err != usage.ErrInvalidTime {
		t.Fatalf("err = %v, want usage.ErrInvalidTime", err)
	}
}

func TestRecordsPageNewestFirst(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	first, err := svc.Records(
		context.Background(),
		coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
		service.RecordQuery{From: ms(1, 0), To: ms(4, 0), Limit: 2},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Records) != 2 || first.NextCursor != "2" {
		t.Fatalf("first page = %+v", first)
	}
	if first.Records[0].At != ms(3, 10) || first.Records[1].At != ms(3, 9) {
		t.Fatalf("expected newest first, got %d then %d", first.Records[0].At, first.Records[1].At)
	}

	second, err := svc.Records(
		context.Background(),
		coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
		service.RecordQuery{From: ms(1, 0), To: ms(4, 0), Limit: 2, Cursor: first.NextCursor},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Records) != 2 || second.NextCursor != "" {
		t.Fatalf("second page = %+v", second)
	}
}

func TestRecordsFilterByChat(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	page, err := svc.Records(
		context.Background(),
		coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
		service.RecordQuery{From: ms(1, 0), To: ms(4, 0), ChatID: "c1"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 2 {
		t.Fatalf("records = %d, want 2", len(page.Records))
	}
	for _, record := range page.Records {
		if record.ChatID != "c1" {
			t.Fatalf("unexpected chat in page: %+v", record)
		}
	}
}

func TestRecordsFilters(t *testing.T) {
	base := usage.Record{ProjectID: "aaaa1111", ChatID: "c1", Provider: "claude", Model: "opus", AccountID: "work"}
	record := func(run string, change func(*usage.Record)) usage.Record {
		r := base
		r.At, r.RunID = ms(1, 9), run
		change(&r)
		return r
	}
	repo := newFakeRepository(
		record("base", func(*usage.Record) {}),
		record("harness", func(r *usage.Record) { r.Provider, r.Model = "codex", "gpt" }),
		record("model", func(r *usage.Record) { r.Model = "haiku" }),
		record("account", func(r *usage.Record) { r.AccountID = "home" }),
		record("chat", func(r *usage.Record) { r.ChatID = "c2" }),
		record("project", func(r *usage.Record) { r.ProjectID, r.ChatID = "bbbb2222", "c3" }),
		record("compaction", func(r *usage.Record) { r.ParentRunID, r.Provider, r.Model = "base", "codex", "gpt" }),
	)
	svc := service.New(repo, testProjects(), nil)
	member := coreaccess.Caller{Email: "member@example.com"}
	for _, test := range []struct {
		name   string
		caller coreaccess.Caller
		query  service.RecordQuery
		want   string
	}{
		{"harness in a chat", admin, service.RecordQuery{ChatID: "c1", Provider: "claude"}, "account base model"},
		{"other harness in the chat", admin, service.RecordQuery{ChatID: "c1", Provider: "codex"}, "compaction harness"},
		{"model", admin, service.RecordQuery{Model: "haiku"}, "model"},
		{"account", admin, service.RecordQuery{AccountID: "home"}, "account"},
		{"project", admin, service.RecordQuery{ProjectID: "bbbb2222"}, "project"},
		{"run with the work done for it", admin, service.RecordQuery{RunID: "base"}, "base compaction"},
		{"run on one harness", admin, service.RecordQuery{RunID: "base", Provider: "claude"}, "base"},
		{"every filter", admin, service.RecordQuery{ProjectID: "aaaa1111", ChatID: "c1", Provider: "claude", Model: "opus", AccountID: "work", RunID: "base"}, "base"},
		{"filters that disagree", admin, service.RecordQuery{RunID: "base", AccountID: "home"}, ""},
		{"member's own project", member, service.RecordQuery{RunID: "base"}, "base compaction"},
		{"run in a project the member cannot see", member, service.RecordQuery{RunID: "project"}, ""},
		{"account across projects", member, service.RecordQuery{AccountID: "work", Provider: "claude"}, "base chat model"},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.query.From, test.query.To = ms(1, 0), ms(2, 0)
			page, err := svc.Records(context.Background(), test.caller, test.query)
			if err != nil {
				t.Fatal(err)
			}
			var runs []string
			for _, record := range page.Records {
				runs = append(runs, record.RunID)
			}
			sort.Strings(runs)
			if got := strings.Join(runs, " "); got != test.want {
				t.Fatalf("runs = %q, want %q", got, test.want)
			}
		})
	}
}

// A provider that reported zero tokens and one that reported nothing both
// have zero counts, and only the first is a measurement.
func TestRecordsTellAReportedZeroFromNoMeasurement(t *testing.T) {
	repo := newFakeRepository(usage.Record{At: ms(1, 9), ChatID: "c", RunID: "older", InputTokens: 5}, usage.Record{At: ms(1, 9), ChatID: "c", RunID: "older-empty"})
	svc := service.New(repo, nil, nil)
	for run, payload := range map[string]string{"zero": `{"input_tokens":0,"output_tokens":0,"model":"gpt-5-codex"}`, "nothing": `{"model":"gpt-5-codex"}`, "absent": ``} {
		svc.RecordRun(context.Background(), service.RunEvent{At: ms(1, 9), ChatID: "c", RunID: run, Provider: "codex", Status: "failed", Usage: json.RawMessage(payload)})
	}
	page, err := svc.Records(context.Background(), admin, service.RecordQuery{From: ms(1, 0), To: ms(2, 0)})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"older": true, "older-empty": false, "zero": true, "nothing": false, "absent": false}
	for _, record := range page.Records {
		if record.TokensReported != want[record.RunID] {
			t.Errorf("%s: tokensReported = %t", record.RunID, record.TokensReported)
		}
		if record.CostUSD != nil {
			t.Errorf("%s: cost = %v, want unknown", record.RunID, *record.CostUSD)
		}
	}
	if len(page.Records) != len(want) {
		t.Fatalf("records = %+v", page.Records)
	}
}

func TestRebuildReproducesRunsThatDidNotComplete(t *testing.T) {
	for _, status := range []string{"failed", "interrupted"} {
		payload := json.RawMessage(`{"input_tokens":5,"output_tokens":1,"model":"gpt-5-codex"}`)
		meta := chat.Meta{ID: "chat", ProjectID: "aaaa1111", Provider: chat.ProviderClaude, Model: "opus"}
		closing := chat.Event{T: 1234, Seq: 9, Type: "usage_update", Status: status, TurnID: "run-1", UserEmail: "owner@example.com",
			Provider: chat.ProviderCodex, AccountID: "work", Usage: payload}
		repo := newFakeRepository()
		svc := service.New(repo, testProjects(), fakeChats{metas: []chat.Meta{meta}, events: map[chat.ID][]chat.Event{"chat": {
			{T: 1200, Seq: 7, Type: "usage_update", TurnID: "run-1", Provider: chat.ProviderCodex, Usage: payload},
			{T: 1230, Seq: 8, Type: "error", TurnID: "run-1", Message: "boom"},
			closing,
		}}})
		svc.RecordRun(context.Background(), service.RunEvent{At: closing.T, ChatID: "chat", ProjectID: "aaaa1111", RunID: "run-1",
			Status: status, AccountID: "work", UserEmail: closing.UserEmail, Provider: "codex", Model: "gpt", Usage: payload})
		live := repo.records[0]
		if live.Status != status || live.AccountID != "work" || live.TotalTokens() != 6 {
			t.Fatalf("live = %+v", live)
		}
		for range 2 {
			if _, err := svc.Rebuild(context.Background(), admin); err != nil {
				t.Fatal(err)
			}
			if len(repo.records) != 1 || !recordsEqual(live, repo.records[0]) {
				t.Fatalf("live = %+v; rebuilt = %+v", live, repo.records)
			}
		}
	}
}

func TestRecordRunUsesProviderCostWhenReported(t *testing.T) {
	repo := newFakeRepository()
	svc := service.New(repo, testProjects(), nil)
	svc.RecordRun(context.Background(), service.RunEvent{
		At:        ms(9, 12),
		ChatID:    "c9",
		ProjectID: "aaaa1111",
		RunID:     "run-9",
		UserEmail: "Member@Example.com",
		Provider:  "claude",
		Usage: json.RawMessage(
			`{"input_tokens":100,"output_tokens":50,"total_cost_usd":0.9,"model":"claude-opus-4-5","num_turns":3}`,
		),
		Scheduled: true,
	})

	if len(repo.records) != 1 {
		t.Fatalf("records = %d, want 1", len(repo.records))
	}
	record := repo.records[0]
	if record.CostUSD == nil || *record.CostUSD != 0.9 || record.Estimated {
		t.Fatalf("expected exact provider cost, got %+v", record)
	}
	if record.Model != "claude-opus-4-5" || record.Turns != 3 || !record.Scheduled {
		t.Fatalf("unexpected record: %+v", record)
	}
	if record.ProjectSlug != "alpha" {
		t.Fatalf("slug = %q, want alpha", record.ProjectSlug)
	}
	if record.UserEmail != "member@example.com" {
		t.Fatalf("email = %q, want lower-cased", record.UserEmail)
	}
}

func TestRecordRunEstimatesAndMarksUnknownCost(t *testing.T) {
	tests := []struct {
		name      string
		usage     string
		model     string
		wantCost  *float64
		estimated bool
	}{
		{
			name:      "known model is estimated",
			usage:     `{"input_tokens":1000000,"output_tokens":0,"model":"gpt-5-codex"}`,
			wantCost:  cost(1.25),
			estimated: true,
		},
		{
			name:  "unknown model stays unpriced",
			usage: `{"input_tokens":1000,"model":"some-private-llm"}`,
		},
		{
			name:  "no tokens stays unpriced rather than zero",
			usage: `{"model":"kimi-k2"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := newFakeRepository()
			svc := service.New(repo, testProjects(), nil)
			svc.RecordRun(context.Background(), service.RunEvent{
				At:       ms(9, 12),
				ChatID:   "c9",
				Provider: "codex",
				Usage:    json.RawMessage(test.usage),
			})
			record := repo.records[0]
			if test.wantCost == nil {
				if record.CostUSD != nil {
					t.Fatalf("cost = %v, want unknown", *record.CostUSD)
				}
				return
			}
			if record.CostUSD == nil {
				t.Fatal("cost = unknown, want an estimate")
			}
			if math.Abs(*record.CostUSD-*test.wantCost) > 1e-9 {
				t.Fatalf("cost = %v, want %v", *record.CostUSD, *test.wantCost)
			}
			if record.Estimated != test.estimated {
				t.Fatalf("estimated = %t, want %t", record.Estimated, test.estimated)
			}
		})
	}
}

func TestRecordRunSkipsRunsWithoutAChat(t *testing.T) {
	repo := newFakeRepository()
	service.New(repo, testProjects(), nil).RecordRun(context.Background(), service.RunEvent{Provider: "claude"})
	if len(repo.records) != 0 {
		t.Fatalf("records = %d, want 0", len(repo.records))
	}
}

func TestRebuildIsIdempotentAndPreservesAttribution(t *testing.T) {
	chats := fakeChats{
		metas: []chat.Meta{
			{ID: "aaaa", ProjectID: "aaaa1111", Provider: chat.ProviderClaude, Model: "claude-sonnet-4-5"},
			{ID: "bbbb", Provider: chat.ProviderCodex, Model: "gpt-5-codex"},
		},
		events: map[chat.ID][]chat.Event{
			"aaaa": {
				{Seq: 1, T: ms(1, 9), Type: "user", Text: "hi"},
				{Seq: 2, T: ms(1, 10), Type: "complete", Usage: json.RawMessage(
					`{"input_tokens":100,"output_tokens":50,"total_cost_usd":0.42}`,
				)},
				{Seq: 3, T: ms(1, 11), Type: "error", Message: "boom"},
			},
			"bbbb": {
				{Seq: 1, T: ms(2, 9), Type: "complete", Usage: json.RawMessage(
					`{"input_tokens":1000000,"cache_read_input_tokens":300000,"output_tokens":0}`,
				)},
			},
		},
	}
	// A live record already exists for the first completion; its user, run id
	// and scheduled flag must survive the rebuild.
	repo := newFakeRepository(usage.Record{
		At: ms(1, 10), ChatID: "aaaa", ProjectID: "aaaa1111", RunID: "live-run",
		UserEmail: "member@example.com", Provider: "claude", Scheduled: true,
	})
	svc := service.New(repo, testProjects(), chats)

	result, err := svc.Rebuild(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	if result.Chats != 2 || result.Records != 2 {
		t.Fatalf("result = %+v", result)
	}
	if result.PreservedActors != 1 {
		t.Fatalf("preserved actors = %d, want 1", result.PreservedActors)
	}

	first := repo.written[0]
	if first[0].ChatID != "aaaa" || first[0].UserEmail != "member@example.com" ||
		first[0].RunID != "live-run" || !first[0].Scheduled {
		t.Fatalf("attribution lost: %+v", first[0])
	}
	if first[0].CostUSD == nil || *first[0].CostUSD != 0.42 || first[0].Estimated {
		t.Fatalf("expected exact reported cost, got %+v", first[0])
	}
	if first[0].ProjectSlug != "alpha" {
		t.Fatalf("slug = %q, want alpha", first[0].ProjectSlug)
	}
	// The codex chat has no cost of its own, so the ledger estimates it and
	// derives provider/model from the chat metadata.
	if first[1].Provider != "codex" || first[1].Model != "gpt-5-codex" {
		t.Fatalf("unexpected provider/model: %+v", first[1])
	}
	if first[1].InputTokens != 700000 || first[1].CacheReadTokens != 300000 ||
		first[1].TotalTokens() != 1000000 {
		t.Fatalf("legacy Codex input was not normalized: %+v", first[1])
	}
	if first[1].CostUSD == nil || !first[1].Estimated ||
		math.Abs(*first[1].CostUSD-0.9125) > 1e-9 {
		t.Fatalf("expected a $0.9125 estimate, got %+v", first[1])
	}
	if first[1].RunID != "bbbb-1" {
		t.Fatalf("rebuilt run id = %q, want chat-seq derived", first[1].RunID)
	}

	if _, err := svc.Rebuild(context.Background(), admin); err != nil {
		t.Fatal(err)
	}
	second := repo.written[1]
	if len(second) != len(first) {
		t.Fatalf("second rebuild wrote %d records, want %d", len(second), len(first))
	}
	for i := range first {
		if first[i] != second[i] && !recordsEqual(first[i], second[i]) {
			t.Fatalf("rebuild is not idempotent at %d:\n%+v\n%+v", i, first[i], second[i])
		}
	}
}

func TestRecordFromChatEventNormalizesOnlyLegacyCodexInput(t *testing.T) {
	prices, err := usage.PriceTable{Models: []usage.ModelPrice{{
		Match: "test-model", InputPerMTok: 3, OutputPerMTok: 15,
		CacheReadPerMTok: 0.3, CacheWritePerMTok: 3.75,
	}}}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	codexChat := chat.Meta{ID: "codex-chat", Provider: chat.ProviderCodex, Model: "test-model"}
	tests := []struct {
		name  string
		usage string
	}{
		{
			name:  "legacy inclusive input",
			usage: `{"input_tokens":10,"output_tokens":4,"cache_read_input_tokens":3,"cache_creation_input_tokens":2}`,
		},
		{
			name:  "versioned disjoint input",
			usage: `{"schema_version":1,"input_tokens":5,"output_tokens":4,"cache_read_input_tokens":3,"cache_creation_input_tokens":2}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record, ok := rebuildOne(t, prices, codexChat, chat.Event{
				Seq: 1, T: ms(1, 9), Type: "complete", Provider: chat.ProviderCodex,
				Usage: json.RawMessage(test.usage),
			})
			if !ok {
				t.Fatal("completion was not rebuilt")
			}
			if record.InputTokens != 5 || record.CacheReadTokens != 3 ||
				record.CacheWriteTokens != 2 || record.OutputTokens != 4 ||
				record.TotalTokens() != 14 {
				t.Fatalf("record = %+v", record)
			}
			const wantCost = 0.0000834
			if record.CostUSD == nil || !record.Estimated ||
				math.Abs(*record.CostUSD-wantCost) > 1e-12 {
				t.Fatalf("cost = %v, want %v", record.CostUSD, wantCost)
			}
		})
	}
}

func TestRebuildPrefersLiveProviderAndModelForLegacyCompletion(t *testing.T) {
	at := ms(2, 9)
	chats := fakeChats{
		metas: []chat.Meta{{
			ID: "switched", Provider: chat.ProviderClaude, Model: "claude-sonnet-4-5",
		}},
		events: map[chat.ID][]chat.Event{
			"switched": {{
				Seq: 1, T: at, Type: "complete",
				Usage: json.RawMessage(`{"input_tokens":10,"cache_read_input_tokens":3}`),
			}},
		},
	}
	repo := newFakeRepository(usage.Record{
		At: at, ChatID: "switched", Provider: "codex", Model: "gpt-5-codex",
	})
	svc := service.New(repo, testProjects(), chats)
	if _, err := svc.Rebuild(context.Background(), admin); err != nil {
		t.Fatal(err)
	}
	record := repo.written[0][0]
	if record.Provider != "codex" || record.Model != "gpt-5-codex" ||
		record.InputTokens != 7 || record.CacheReadTokens != 3 {
		t.Fatalf("live attribution was not preserved: %+v", record)
	}
}

func TestSetPricesNormalizesAndStamps(t *testing.T) {
	repo := newFakeRepository()
	svc := service.New(repo, testProjects(), nil)
	saved, err := svc.SetPrices(context.Background(), admin, usage.PriceTable{
		Models: []usage.ModelPrice{{Match: "MY-MODEL", InputPerMTok: 1, OutputPerMTok: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Models[0].Match != "my-model" || saved.UpdatedAt == 0 {
		t.Fatalf("unexpected saved table: %+v", saved)
	}
	if _, err := svc.SetPrices(context.Background(), admin, usage.PriceTable{}); err != usage.ErrInvalidPrice {
		t.Fatalf("err = %v, want usage.ErrInvalidPrice", err)
	}
}

func TestRebuiltRecordUsesPersistedRunAttribution(t *testing.T) {
	record, ok := rebuildOne(t, usage.PriceTable{}, chat.Meta{ID: "chat", Provider: chat.ProviderClaude}, chat.Event{
		T: 1234, Seq: 8, Type: "complete", TurnID: "durable-run", UserEmail: "removed-user@example.com", ScheduledTaskID: "task",
	})
	if !ok || record.UserEmail != "removed-user@example.com" || record.RunID != "durable-run" || !record.Scheduled {
		t.Fatalf("lost event attribution: %#v", record)
	}
}

func TestApplicationUsageMatchesLiveAndRebuiltRecords(t *testing.T) {
	for _, applicationID := range []string{"build-monitor", "scheduled-tasks"} {
		t.Run(applicationID, func(t *testing.T) {
			usage := json.RawMessage(`{"input_tokens":5,"output_tokens":1,"total_cost_usd":0.09,"model":"example-model"}`)
			meta := chat.Meta{ID: "chat", ProjectID: "aaaa1111", Provider: chat.ProviderClaude}
			completion := chat.Event{
				T: 1234, Seq: 8, Type: "complete", TurnID: "run-1", UserEmail: "owner@example.com",
				ApplicationID: applicationID, ApplicationRequestID: "request-1", Provider: chat.ProviderClaude, Usage: usage,
			}
			repo := newFakeRepository()
			svc := service.New(repo, testProjects(), fakeChats{
				metas: []chat.Meta{meta}, events: map[chat.ID][]chat.Event{"chat": {completion}},
			})
			svc.RecordRun(context.Background(), service.RunEvent{
				At: completion.T, ChatID: string(meta.ID), ProjectID: string(meta.ProjectID), RunID: completion.TurnID,
				UserEmail: completion.UserEmail, ApplicationID: applicationID, ApplicationRequestID: "request-1",
				Provider: string(meta.Provider), Usage: usage, Status: "succeeded",
			})
			if len(repo.records) != 1 {
				t.Fatalf("live records = %+v", repo.records)
			}
			live := repo.records[0]
			if live.ApplicationID != applicationID || live.ApplicationRequestID != "request-1" || live.Scheduled {
				t.Fatalf("lost application origin: %+v", live)
			}
			if _, err := svc.Rebuild(context.Background(), admin); err != nil {
				t.Fatal(err)
			}
			if len(repo.records) != 1 || !recordsEqual(live, repo.records[0]) {
				t.Fatalf("live/rebuild mismatch: live=%+v rebuilt=%+v", live, repo.records)
			}
		})
	}
}

func TestRebuildRepairsApplicationScheduledFlagAndPreservesLegacy(t *testing.T) {
	for _, tc := range []struct {
		name             string
		eventApplication string
		priorApplication string
		wantApplication  string
		wantRequest      string
		wantScheduled    bool
	}{
		{"persisted origin repairs old flag", "build-monitor", "", "build-monitor", "request-1", false},
		{"live origin survives legacy events", "", "build-monitor", "build-monitor", "request-1", false},
		{"legacy scheduler attribution survives", "", "", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			completion := chat.Event{T: 1234, Seq: 8, Type: "complete", TurnID: "run-1", ApplicationID: tc.eventApplication}
			if completion.ApplicationID != "" {
				completion.ApplicationRequestID = "request-1"
			}
			prior := usage.Record{At: completion.T, ChatID: "chat", RunID: completion.TurnID, Scheduled: true, ApplicationID: tc.priorApplication}
			if prior.ApplicationID != "" {
				prior.ApplicationRequestID = "request-1"
			}
			repo := newFakeRepository(prior)
			svc := service.New(repo, nil, fakeChats{
				metas:  []chat.Meta{{ID: "chat", Provider: chat.ProviderClaude}},
				events: map[chat.ID][]chat.Event{"chat": {completion}},
			})
			for n := 0; n < 2; n++ {
				if _, err := svc.Rebuild(context.Background(), admin); err != nil {
					t.Fatal(err)
				}
				if len(repo.records) != 1 {
					t.Fatalf("records = %+v", repo.records)
				}
				got := repo.records[0]
				if got.ApplicationID != tc.wantApplication || got.ApplicationRequestID != tc.wantRequest || got.Scheduled != tc.wantScheduled {
					t.Fatalf("rebuild %d attribution = %+v", n, got)
				}
			}
		})
	}
}

// rebuildOne rebuilds an empty ledger from one chat with one event, priced
// by prices, and returns the record it produced, if any.
func rebuildOne(t *testing.T, prices usage.PriceTable, chatMeta chat.Meta, event chat.Event) (usage.Record, bool) {
	t.Helper()
	repo := newFakeRepository()
	repo.prices = prices
	svc := service.New(repo, nil, fakeChats{
		metas:  []chat.Meta{chatMeta},
		events: map[chat.ID][]chat.Event{chatMeta.ID: {event}},
	})
	if _, err := svc.Rebuild(context.Background(), admin); err != nil {
		t.Fatal(err)
	}
	if len(repo.written) != 1 || len(repo.written[0]) == 0 {
		return usage.Record{}, false
	}
	return repo.written[0][0], true
}

// admin is an administrator caller.
var admin = coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}

func TestAdministratorOnlyOperationsRefuseMembers(t *testing.T) {
	repo := newFakeRepository()
	svc := service.New(repo, testProjects(), fakeChats{})
	member := coreaccess.Caller{Email: "member@example.com"}
	ctx := context.Background()

	if _, err := svc.Prices(ctx, member); err != usage.ErrAdminRequired {
		t.Fatalf("Prices err = %v, want ErrAdminRequired", err)
	}
	if _, err := svc.SetPrices(ctx, member, usage.PriceTable{
		Models: []usage.ModelPrice{{Match: "x", InputPerMTok: 1}},
	}); err != usage.ErrAdminRequired {
		t.Fatalf("SetPrices err = %v, want ErrAdminRequired", err)
	}
	if _, err := svc.Rebuild(ctx, member); err != usage.ErrAdminRequired {
		t.Fatalf("Rebuild err = %v, want ErrAdminRequired", err)
	}
	if len(repo.written) != 0 || repo.prices.Models[0].Match == "x" {
		t.Fatal("a refused operation changed the ledger")
	}
}

func TestSummaryFallsBackToProjectGrouping(t *testing.T) {
	svc := service.New(testLedger(), testProjects(), nil)
	for _, groupBy := range []service.GroupBy{"", "nonsense", " MODEL "} {
		summary, err := svc.Summary(context.Background(), admin, service.Query{From: ms(1, 0), To: ms(4, 0), GroupBy: groupBy})
		if err != nil {
			t.Fatal(err)
		}
		want := service.GroupBy(usage.GroupByProject)
		if groupBy == " MODEL " {
			want = usage.GroupByModel
		}
		if summary.GroupBy != want {
			t.Fatalf("groupBy %q = %q, want %q", groupBy, summary.GroupBy, want)
		}
	}
}
