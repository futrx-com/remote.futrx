package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"reflect"
	"slices"
	"testing"
	"time"

	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

func TestWorkspaceSearchRanksChatTitleAndProjectMatches(t *testing.T) {
	projects := []projectservice.Meta{{ID: "aaaa", Name: "test", Slug: "test"}}
	metas := []service.Meta{
		{ID: "aaaa", Title: "Postgres migration for user settings"},
		{ID: "bbbb", Title: "Set up Nginx reverse proxy with TLS", ProjectID: "aaaa"},
		{ID: "cccc", Title: "Test"},
	}
	result := service.SearchWorkspace(metas, projects, service.WorkspaceSearchQuery{Query: "test"}, time.UnixMilli(0))
	if len(result.Hits) != 2 {
		t.Fatalf("hits: %+v", result.Hits)
	}
	first, second := result.Hits[0], result.Hits[1]
	if first.Chat.ID != "cccc" || first.MatchedField != "title" || !slices.Equal(first.TitleSpans, []service.TextSpan{{Start: 0, End: 4}}) {
		t.Fatalf("title match: %+v", first)
	}
	if second.Chat.ID != "bbbb" || second.MatchedField != "project" || len(second.TitleSpans) != 0 {
		t.Fatalf("project match: %+v", second)
	}
}

func TestWorkspaceSearchFacetCountsAndDateSort(t *testing.T) {
	projects := []projectservice.Meta{{ID: "aaaa", Name: "Ops"}}
	metas := []service.Meta{
		{ID: "aaaa", Title: "Zebra ops", ProjectID: "aaaa", Provider: chat.ProviderClaude, Model: "opus", CreatedAt: 10, LastMessageAt: 100},
		{ID: "bbbb", Title: "Able ops", ProjectID: "aaaa", Provider: chat.ProviderClaude, Model: "sonnet", CreatedAt: 20, LastMessageAt: 90},
		{ID: "cccc", Title: "Delta ops", ProjectID: "aaaa", Provider: chat.ProviderCodex, Model: "gpt", CreatedAt: 30, LastMessageAt: 80},
		{ID: "dddd", Title: "Old ops", ProjectID: "aaaa", Provider: chat.ProviderClaude, Model: "old", CreatedAt: 9, LastMessageAt: 200},
		{ID: "eeee", Title: "Other name", Provider: chat.ProviderClaude, Model: "other", CreatedAt: 20},
	}
	from, to := int64(10), int64(30)
	selection := service.WorkspaceSearchSelection{
		Facets:    map[string][]string{"provider": {"claude"}, "model": {"opus", "sonnet"}},
		DateField: "createdAt", From: &from, To: &to,
	}
	result := service.SearchWorkspace(metas, projects, service.WorkspaceSearchQuery{
		WorkspaceSearchSelection: selection, Query: "ops", Sort: "title", WithCounts: true,
	}, time.UnixMilli(250))
	if !result.Counted || result.Total != 5 || len(result.Hits) != 2 ||
		result.Hits[0].Chat.ID != "bbbb" || result.Hits[1].Chat.ID != "aaaa" {
		t.Fatalf("unexpected sorted results: %+v", result)
	}
	if !reflect.DeepEqual(result.Counts["model"], map[string]int{"opus": 1, "sonnet": 1}) {
		t.Fatalf("model counts: %v", result.Counts["model"])
	}
	delete(selection.Facets, "model")
	if ids := service.WorkspaceMessageChatIDs(metas, projects, selection); !slices.Equal(ids, []service.ID{"aaaa", "bbbb", "eeee"}) {
		t.Fatalf("message chat scope: %v", ids)
	}
}

func TestWorkspaceMatcherPreservesFuzzyUnicodeAndUTF16Highlights(t *testing.T) {
	for _, tc := range []struct {
		query, field string
		spans        []service.TextSpan
	}{
		{"cafe", "😀 Café", []service.TextSpan{{Start: 3, End: 7}}},
		{"wss", "workspace sidebar state", []service.TextSpan{{Start: 0, End: 1}, {Start: 10, End: 11}, {Start: 18, End: 19}}},
		{"serch", "search settings", []service.TextSpan{{Start: 0, End: 6}}},
		{"→", "a → b", []service.TextSpan{{Start: 2, End: 3}}},
		{"ملفات۵", "ملفات 5", []service.TextSpan{{Start: 0, End: 5}, {Start: 6, End: 7}}},
		{"sidebar other", "workspace sidebar state", nil},
	} {
		t.Run(tc.query, func(t *testing.T) {
			result := service.SearchWorkspace([]service.Meta{{ID: "aaaa", Title: tc.field}}, nil, service.WorkspaceSearchQuery{Query: tc.query}, time.Now())
			matched := len(result.Hits) == 1
			var spans []service.TextSpan
			if matched {
				spans = result.Hits[0].TitleSpans
			}
			if matched != (tc.spans != nil) || (matched && !slices.Equal(spans, tc.spans)) {
				t.Fatalf("match = %v spans = %v, want %v", matched, spans, tc.spans)
			}
		})
	}
}
