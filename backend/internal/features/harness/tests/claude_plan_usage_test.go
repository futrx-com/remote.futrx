package tests

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// claudeFakeClaudeUsage answers get_usage for whichever account the config
// directory signs in as, the way Claude Code's /usage data would.
const claudeFakeClaudeUsage = `
case "$1" in
auth)
  printf '%s\n' '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"max"}' ;;
-p)
  [ -z "$ANTHROPIC_API_KEY" ] || exit 4
  IFS= read -r request
  case "$request" in *'"subtype":"get_usage"'*'"skip_behaviors":true'*|*'"skip_behaviors":true'*'"subtype":"get_usage"'*) ;; *) exit 3 ;; esac
  config="$CLAUDE_CONFIG_DIR/.claude.json"
  account=$(sed -n 's/.*"emailAddress": *"\([^"]*\)".*/\1/p' "$config")
  case "$account" in
  one@example.test)
    printf '%s' '{"claudeAiOauth":{"refreshToken":"refreshed-one"}}' > "$CLAUDE_CONFIG_DIR/.credentials.json"
    printf '%s\n' '{"type":"control_response","response":{"subtype":"success","request_id":"remote-plan-usage","response":{"subscription_type":"max","rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":24,"resets_at":"2026-09-25T18:00:00Z"},"seven_day":{"utilization":61.5,"resets_at":"2026-09-30T09:00:00.5+00:00"},"seven_day_sonnet":{"utilization":3,"resets_at":null}}}}}' ;;
  two@example.test)
    printf '%s\n' '{"type":"control_response","response":{"subtype":"error","request_id":"remote-plan-usage","error":"OAuth token has expired"}}' ;;
  three@example.test)
    printf '%s\n' '{"type":"control_response","response":{"subtype":"success","request_id":"remote-plan-usage","response":{"subscription_type":null,"rate_limits_available":false,"rate_limits":null}}}' ;;
  host@example.test)
    printf '%s\n' '{"type":"system","subtype":"status"}'
    printf '%s\n' '{"type":"control_response","response":{"subtype":"success","request_id":"remote-plan-usage","response":{"rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":7,"resets_at":null},"seven_day":null}}}}' ;;
  esac ;;
esac
`

func claudeUsageWindows(windows []service.Quota) []string {
	var out []string
	for _, window := range windows {
		entry := string(window.Window) + "="
		if window.UsedPercent != nil {
			entry += strconv.FormatFloat(*window.UsedPercent, 'f', -1, 64)
		}
		if window.ResetsAt != 0 {
			entry += "@" + time.Unix(window.ResetsAt, 0).UTC().Format(time.RFC3339)
		}
		out = append(out, entry)
	}
	return out
}

func TestClaudeReadPlanUsageReadsEverySavedAccountInItsOwnHome(t *testing.T) {
	claudeInstallFakeClaude(t, claudeFakeClaudeUsage)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"saved-one"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-one","emailAddress":"one@example.test"}}`,
	)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: claudeTestClaudeCredential("saved-one", "uuid-one", "one@example.test")},
			{ID: "two", Label: "Two", Credential: claudeTestClaudeCredential("saved-two", "uuid-two", "two@example.test")},
			{ID: "three", Label: "Three", Credential: claudeTestClaudeCredential("saved-three", "uuid-three", "three@example.test")},
		},
	}}
	provider := claudeNewTestRuntime(module.BuildDependencies{
		Accounts: auth.NewAccountVault(store, claudeAllowAccountUse{}),
	}).Lookup(service.ProviderClaude).(*claude.Provider)

	usages := provider.ReadPlanUsage(context.Background())
	if len(usages) != 3 {
		t.Fatalf("usages = %#v; want one per saved account and none for the host", usages)
	}
	if usages[0].AccountID != "one" || usages[0].Err != nil ||
		!reflect.DeepEqual(claudeUsageWindows(usages[0].Windows), []string{
			"session=24@2026-09-25T18:00:00Z", "weekly=61.5@2026-09-30T09:00:00Z",
		}) {
		t.Fatalf("account one = %+v (%v)", usages[0], claudeUsageWindows(usages[0].Windows))
	}
	if usages[1].AccountID != "two" || usages[1].Err == nil || !strings.Contains(usages[1].Err.Error(), "OAuth token has expired") {
		t.Fatalf("account two = %+v", usages[1])
	}
	if usages[2].AccountID != "three" || usages[2].Err == nil || !strings.Contains(usages[2].Err.Error(), "did not report plan limits") {
		t.Fatalf("account three = %+v", usages[2])
	}

	// The CLI refreshed account one's sign-in while reading; the vault keeps
	// it, the host follows it because one is the active account, and nothing
	// else changed.
	if saved := string(store.accounts.Accounts[0].Credential); !strings.Contains(saved, "refreshed-one") {
		t.Fatalf("refreshed login was not saved: %s", saved)
	}
	if saved := string(store.accounts.Accounts[1].Credential); !strings.Contains(saved, "saved-two") {
		t.Fatalf("account two changed: %s", saved)
	}
	if credentials := claudeReadFile(t, filepath.Join(host, ".credentials.json")); !strings.Contains(credentials, "refreshed-one") {
		t.Fatalf("the host login did not follow the active account's refresh: %s", credentials)
	}
}

func TestClaudeReadPlanUsageReadsTheHostLoginOnlyWhileNoAccountIsActive(t *testing.T) {
	claudeInstallFakeClaude(t, claudeFakeClaudeUsage)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-api-key")
	claudeWriteHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"host"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-host","emailAddress":"host@example.test"}}`,
	)

	for _, test := range []struct {
		name     string
		accounts auth.AccountSet
		want     []string
	}{
		{name: "no saved accounts", want: []string{"=session=7"}},
		{name: "saved account not active", accounts: auth.AccountSet{Accounts: []auth.AccountRecord{
			{ID: "three", Label: "Three", Credential: claudeTestClaudeCredential("saved-three", "uuid-three", "three@example.test")},
		}}, want: []string{"three=error", "=session=7"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &claudeMemoryAccountStore{accounts: test.accounts}
			provider := claudeNewTestRuntime(module.BuildDependencies{
				Accounts: auth.NewAccountVault(store, claudeAllowAccountUse{}),
			}).Lookup(service.ProviderClaude).(*claude.Provider)
			var got []string
			for _, usage := range provider.ReadPlanUsage(context.Background()) {
				entry := usage.AccountID + "="
				if usage.Err != nil {
					entry += "error"
				}
				entry += strings.Join(claudeUsageWindows(usage.Windows), ",")
				got = append(got, entry)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("usages = %v; want %v", got, test.want)
			}
		})
	}
}

func TestClaudeReadPlanUsageSkipsAHostWithoutASubscriptionLogin(t *testing.T) {
	claudeInstallFakeClaude(t, `exit 9`)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host, `{"mcpOAuth":{}}`, `{}`)
	provider := claudeNewTestRuntime(module.BuildDependencies{}).Lookup(service.ProviderClaude).(*claude.Provider)
	if usages := provider.ReadPlanUsage(context.Background()); len(usages) != 0 {
		t.Fatalf("usages = %+v", usages)
	}
}

// The host login's plan is read through get_usage; only the windows the
// answer reports with a usable utilization are kept, each measured when it
// was read.
func TestClaudeUsageReportKeepsOnlyReportedWindows(t *testing.T) {
	claudeInstallFakeClaude(t, `
if [ "$1" = "-p" ]; then
  IFS= read -r request
  printf '{"type":"control_response","response":{"subtype":"success","request_id":"remote-plan-usage","response":%s}}\n' "$FAKE_CLAUDE_USAGE_REPORT"
fi
`)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host, `{"claudeAiOauth":{"refreshToken":"host"}}`, `{}`)
	provider := claudeNewTestRuntime(module.BuildDependencies{}).Lookup(service.ProviderClaude).(*claude.Provider)
	for _, test := range []struct {
		name string
		raw  string
		want []string
	}{
		{name: "unavailable", raw: `{"rate_limits_available":false,"rate_limits":{"five_hour":{"utilization":5}}}`},
		{name: "null limits", raw: `{"rate_limits_available":true,"rate_limits":null}`},
		{name: "unknown utilization", raw: `{"rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":null,"resets_at":"2026-09-25T18:00:00Z"}}}`},
		{name: "negative utilization", raw: `{"rate_limits_available":true,"rate_limits":{"seven_day":{"utilization":-1}}}`},
		{name: "unreadable reset", raw: `{"rate_limits_available":true,"rate_limits":{"seven_day":{"utilization":100,"resets_at":"soon"}}}`, want: []string{"weekly=100"}},
		{name: "zero", raw: `{"rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":0,"resets_at":"2026-09-25T18:00:00Z"}}}`, want: []string{"session=0@2026-09-25T18:00:00Z"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !json.Valid([]byte(test.raw)) {
				t.Fatalf("report %s is not JSON", test.raw)
			}
			t.Setenv("FAKE_CLAUDE_USAGE_REPORT", test.raw)
			before := time.Now().UnixMilli()
			usages := provider.ReadPlanUsage(context.Background())
			after := time.Now().UnixMilli()
			if len(usages) != 1 || usages[0].AccountID != "" || usages[0].Err != nil {
				t.Fatalf("usages = %+v; want one reading of the host login", usages)
			}
			windows := usages[0].Windows
			if got := claudeUsageWindows(windows); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("windows = %v; want %v", got, test.want)
			}
			for _, window := range windows {
				if window.MeasuredAt < before || window.MeasuredAt > after {
					t.Fatalf("measured at %d; want the read time, between %d and %d", window.MeasuredAt, before, after)
				}
			}
		})
	}
}
