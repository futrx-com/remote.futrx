package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

func TestCodexharnessCodexQuotaReadingsSelectProductAndWindowDuration(t *testing.T) {
	const now = int64(1787563000123)
	for _, test := range []struct {
		name string
		raw  string
		want []service.Quota
	}{
		{
			name: "absolute reset and duration determine windows",
			raw:  `{"rateLimits":{"limitId":"codex","primary":{"usedPercent":80,"windowDurationMins":10080,"resetsAt":1788000000},"secondary":{"usedPercent":0,"windowDurationMins":300,"resetsAt":1787563200}}}`,
			want: []service.Quota{codexharnessQuotaReading(service.QuotaWindowSession, 0, 1787563200, now), codexharnessQuotaReading(service.QuotaWindowWeekly, 80, 1788000000, now)},
		},
		{
			name: "weekly only primary",
			raw:  `{"rateLimits":{"limitId":"codex","primary":{"usedPercent":0,"windowDurationMins":10080,"resetsAt":1788000000}}}`,
			want: []service.Quota{codexharnessQuotaReading(service.QuotaWindowWeekly, 0, 1788000000, now)},
		},
		{
			name: "legacy bucket without identity",
			raw:  `{"rateLimits":{"primary":{"usedPercent":12.5,"windowDurationMins":300,"resetsAt":null}}}`,
			want: []service.Quota{codexharnessQuotaReading(service.QuotaWindowSession, 12.5, 0, now)},
		},
		{
			name: "codex map bucket overrides legacy and unrelated products",
			raw:  `{"rateLimits":{"limitId":"codex_other","primary":{"usedPercent":99,"windowDurationMins":300}},"rateLimitsByLimitId":{"codex":{"limitId":"codex","primary":{"usedPercent":10,"windowDurationMins":300}},"other":"invalid unrelated product"}}`,
			want: []service.Quota{codexharnessQuotaReading(service.QuotaWindowSession, 10, 0, now)},
		},
		{
			name: "duplicate duration emits only first reading",
			raw:  `{"rateLimits":{"primary":{"usedPercent":10,"windowDurationMins":300},"secondary":{"usedPercent":20,"windowDurationMins":300}}}`,
			want: []service.Quota{codexharnessQuotaReading(service.QuotaWindowSession, 10, 0, now)},
		},
		{
			name: "credit balance is its own reading",
			raw:  `{"rateLimits":{"primary":{"usedPercent":10,"windowDurationMins":300},"credits":{"hasCredits":true,"unlimited":false,"balance":"12.50"}}}`,
			want: []service.Quota{codexharnessQuotaReading(service.QuotaWindowSession, 10, 0, now), {Window: service.QuotaCredits, Balance: "12.50", MeasuredAt: now}},
		},
		{
			name: "zero credits are a reading",
			raw:  `{"rateLimits":{"credits":{"hasCredits":false,"unlimited":false,"balance":"0"}}}`,
			want: []service.Quota{{Window: service.QuotaCredits, Balance: "0", MeasuredAt: now}},
		},
		{name: "unknown credits are not", raw: `{"rateLimits":{"credits":{"hasCredits":false,"unlimited":false,"balance":null}}}`},
		{name: "explicit other product", raw: `{"rateLimits":{"limitId":"codex_other","primary":{"usedPercent":20,"windowDurationMins":300}}}`},
		{name: "map without codex has no fallback", raw: `{"rateLimits":{"primary":{"usedPercent":20,"windowDurationMins":300}},"rateLimitsByLimitId":{"other":{}}}`},
		{name: "mismatched map identity", raw: `{"rateLimitsByLimitId":{"codex":{"limitId":"other","primary":{"usedPercent":20,"windowDurationMins":300}}}}`},
		{name: "unknown durations", raw: `{"rateLimits":{"primary":{"usedPercent":20,"windowDurationMins":15},"secondary":{"usedPercent":20,"windowDurationMins":43200}}}`},
		{name: "missing duration", raw: `{"rateLimits":{"primary":{"usedPercent":20}}}`},
		{name: "missing percentage", raw: `{"rateLimits":{"primary":{"windowDurationMins":300}}}`},
		{name: "negative percentage", raw: `{"rateLimits":{"primary":{"usedPercent":-1,"windowDurationMins":300}}}`},
		{name: "missing payload", raw: `{}`},
		{name: "null payload", raw: `{"rateLimits":null}`},
		{name: "malformed payload", raw: `{"rateLimits":"not an object"}`},
		{name: "wrong number type", raw: `{"rateLimits":{"primary":{"usedPercent":"20","windowDurationMins":300}}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := codex.RateLimitQuotas(json.RawMessage(test.raw), now); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("readings = %#v; want %#v", got, test.want)
			}
		})
	}
}

// codexharnessQuotaReading returns the quota reading of window at percent,
// resetting at reset and measured at measured.
func codexharnessQuotaReading(window service.QuotaWindow, percent float64, reset, measured int64) service.Quota {
	return service.Quota{Window: window, UsedPercent: &percent, ResetsAt: reset, MeasuredAt: measured}
}

func TestCodexharnessAppServerQuotaNotificationPreservesNativeEventAndUsage(t *testing.T) {
	raw := `{"rateLimits":{"limitId":"codex","primary":{"usedPercent":25,"windowDurationMins":300,"resetsAt":1787563200}}}`
	events, err := codexharnessTurnEvents(t, service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1"}, "Codex", "thread-1",
		`{"method":"thread/tokenUsage/updated","params":{"tokenUsage":{"last":{"inputTokens":10,"outputTokens":4}}}}`,
		`{"method":"account/rateLimits/updated","params":`+raw+`}`,
		`{"method":"turn/completed","params":{"turn":{"status":"completed"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	quotas := codexharnessNativeEvents(events, "account/rateLimits/updated")
	if len(quotas) != 2 || quotas[0].Type != service.EventProviderNative || quotas[1].Type != service.EventQuotaUpdated {
		t.Fatalf("events = %#v", quotas)
	}
	for _, event := range quotas {
		if event.Provider != service.ProviderCodex || event.ConversationID != "chat-1" || event.Native == nil || event.Native.Method != "account/rateLimits/updated" || string(event.Raw) != raw {
			t.Fatalf("event identity or native payload lost: %#v", event)
		}
	}
	if string(quotas[0].Data) != raw || quotas[1].Quota == nil || quotas[1].Quota.MeasuredAt != quotas[1].T {
		t.Fatalf("native data or measured time lost: %#v", quotas)
	}
	completed := codexharnessEventsOfType(events, service.EventRunCompleted)
	if len(completed) != 1 {
		t.Fatalf("events = %#v", events)
	}
	usage, ok := service.ParseUsage(completed[0].Usage)
	if !ok || usage.InputTokens != 10 || usage.OutputTokens != 4 {
		t.Fatalf("quota replaced token usage: %#v", usage)
	}

	// The run goes through Codex's adapter: MiniMax's own adapter keeps the
	// rate-limit notifications native through its provider ID.
	for _, provider := range []service.ProviderID{service.ProviderCodex} {
		payload := raw
		if provider == service.ProviderCodex {
			payload = `{"rateLimits":"malformed"}`
		}
		events, err := codexharnessTurnEvents(t, service.RunRequest{Provider: provider}, string(provider), "thread-1",
			`{"method":"account/rateLimits/updated","params":`+payload+`}`, codexharnessTurnCompleted)
		if err != nil {
			t.Fatal(err)
		}
		if quotas := codexharnessNativeEvents(events, "account/rateLimits/updated"); len(quotas) != 1 || quotas[0].Type != service.EventProviderNative {
			t.Fatalf("invalid or unrelated-provider quota changed native fallback: %#v", quotas)
		}
	}
}

// A turn reports its account's windows through the app server's own rate-limit
// updates. Remote never reads them: the app server finishes in-flight requests
// before it exits, so an unanswered read would hold back the end of the turn.
func TestCodexharnessRunAppServerCollectsLiveQuotaWithoutReadingIt(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "read-requested")
	script := fmt.Sprintf(`
while IFS= read -r line; do
 case "$line" in
  *'account/rateLimits/read'*) : > %q ;;
  *'"id":1'*) printf '%%s\n' '{"id":1,"result":{}}' ;;
  *'"id":2'*) printf '%%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
  *'"id":3'*)
   printf '%%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress"}}}'
   printf '%%s\n' '{"method":"account/rateLimits/updated","params":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":40,"windowDurationMins":300}}}}'
   printf '%%s\n' '{"method":"account/rateLimits/updated","params":{"rateLimits":{"limitId":"codex","secondary":{"usedPercent":80,"windowDurationMins":10080}}}}'
   printf '%%s\n' '{"method":"turn/completed","params":{"turn":{"status":"completed"}}}'
   ;;
 esac
done`, marker)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var events []service.Event
	err := codexharnessRun(t, ctx, exec.CommandContext(ctx, "sh", "-c", script), service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1", Prompt: "work"}, "Codex", func(event service.Event) { events = append(events, event) })
	if err != nil {
		t.Fatal(err)
	}
	var windows []string
	for _, event := range events {
		if event.Type == service.EventQuotaUpdated {
			windows = append(windows, fmt.Sprintf("%s=%v", event.Quota.Window, *event.Quota.UsedPercent))
		}
	}
	if want := []string{"session=40", "weekly=80"}; !reflect.DeepEqual(windows, want) || events[len(events)-1].Type != service.EventRunCompleted {
		t.Fatalf("quota windows = %v; want %v; events = %#v", windows, want, events)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the harness requested account/rateLimits/read (marker stat: %v)", err)
	}
}
