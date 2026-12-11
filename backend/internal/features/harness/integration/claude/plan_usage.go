package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// planUsageReader reads the plan limits of the host login and of every saved
// account. Saved accounts are read as the system, because quota sampling has
// no user; what callers see of the readings is filtered by permission.
type planUsageReader struct {
	// accounts is nil when saved accounts are unavailable.
	accounts              *auth.AccountService
	host                  service.HostEnvironment
	credentialSyncTimeout time.Duration
}

var _ service.PlanUsageReader = (*Provider)(nil)

// claudeUsageReport is the part of a get_usage answer that describes the
// plan: the same rows Claude Code's /usage shows as "Current session" and
// "Current week (all models)".
type claudeUsageReport struct {
	RateLimitsAvailable bool `json:"rate_limits_available"`
	RateLimits          *struct {
		FiveHour *claudeUsageWindow `json:"five_hour"`
		SevenDay *claudeUsageWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

// claudeUsageWindow is one plan window in a get_usage answer.
type claudeUsageWindow struct {
	// Utilization is the percentage of the window used, 0-100.
	Utilization *float64 `json:"utilization"`
	// ResetsAt is an ISO 8601 timestamp.
	ResetsAt *string `json:"resets_at"`
}

// hostHasSubscriptionLogin reports whether the host CLI is signed in to a
// Claude subscription, the only login with plan limits to read.
func hostHasSubscriptionLogin(host service.HostEnvironment) bool {
	credentials, err := readJSONObject(claudeCredentialPath(host))
	return err == nil && len(credentials["claudeAiOauth"]) > 0
}

// readClaudeUsage runs the CLI headless against configDir, or the host's own
// config when configDir is empty, and returns the plan windows its get_usage
// answer reports. Closing the CLI's input after the answer ends it before any
// prompt.
func readClaudeUsage(ctx context.Context, configDir string, environ []string) ([]service.Quota, error) {
	ctx, cancel := context.WithTimeout(ctx, service.PlanUsageAccountReadTimeout)
	defer cancel()

	cmd := exec.Command("claude",
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
	cmd.Env = claudeUsageEnv(environ, configDir)
	cmd.Dir = os.TempDir()
	var report claudeUsageReport
	stderr, err := harnessruntime.Converse(ctx, cmd, planUsageExitGrace, func(stdin io.Writer, stdout io.Reader) error {
		var err error
		report, err = requestClaudeUsage(stdin, stdout)
		return err
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("Claude usage read timed out: %w", ctx.Err())
		}
		if stderr != "" {
			return nil, fmt.Errorf("%w; claude: %s", err, stderr)
		}
		return nil, err
	}
	return report.windows(time.Now()), nil
}

// claudeUsageEnv points the CLI at configDir, or leaves the host's own
// config in place when configDir is empty. API credentials are dropped
// either way, so the CLI reports the subscription login's plan.
func claudeUsageEnv(base []string, configDir string) []string {
	if configDir != "" {
		return isolatedClaudeAuthEnvFor(base, configDir)
	}
	out := make([]string, 0, len(base))
	for _, env := range base {
		if strings.HasPrefix(env, "ANTHROPIC_API_KEY=") ||
			strings.HasPrefix(env, "ANTHROPIC_AUTH_TOKEN=") ||
			strings.HasPrefix(env, "CLAUDE_CODE_OAUTH_TOKEN=") {
			continue
		}
		out = append(out, env)
	}
	return out
}

// requestClaudeUsage sends the get_usage control request and waits for its
// answer, skipping any other line the CLI prints.
func requestClaudeUsage(stdin io.Writer, stdout io.Reader) (claudeUsageReport, error) {
	if err := json.NewEncoder(stdin).Encode(map[string]any{
		"type":       "control_request",
		"request_id": claudeUsageRequestID,
		"request":    map[string]any{"subtype": "get_usage", "skip_behaviors": true},
	}); err != nil {
		return claudeUsageReport{}, fmt.Errorf("send Claude usage request: %w", err)
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var line struct {
			Type     string `json:"type"`
			Response struct {
				Subtype   string          `json:"subtype"`
				RequestID string          `json:"request_id"`
				Error     string          `json:"error"`
				Response  json.RawMessage `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) != nil || line.Type != "control_response" ||
			line.Response.RequestID != claudeUsageRequestID {
			continue
		}
		if line.Response.Subtype != "success" {
			message := strings.TrimSpace(line.Response.Error)
			if message == "" {
				message = "the request failed"
			}
			return claudeUsageReport{}, fmt.Errorf("Claude could not report usage: %s", message)
		}
		var report claudeUsageReport
		if err := json.Unmarshal(line.Response.Response, &report); err != nil {
			return claudeUsageReport{}, fmt.Errorf("decode Claude usage: %w", err)
		}
		return report, nil
	}
	if err := scanner.Err(); err != nil {
		return claudeUsageReport{}, err
	}
	return claudeUsageReport{}, errors.New("Claude exited before reporting usage")
}

// windows returns the report's five-hour and weekly windows as quotas
// measured at now, skipping a window without a valid utilization. It returns
// nil when the report has no rate limits.
func (r claudeUsageReport) windows(now time.Time) []service.Quota {
	if !r.RateLimitsAvailable || r.RateLimits == nil {
		return nil
	}
	var windows []service.Quota
	for _, pair := range []struct {
		window service.QuotaWindow
		source *claudeUsageWindow
	}{
		{service.QuotaWindowSession, r.RateLimits.FiveHour},
		{service.QuotaWindowWeekly, r.RateLimits.SevenDay},
	} {
		// Like /usage, a window without a utilization is not shown at all.
		source := pair.source
		if source == nil || source.Utilization == nil ||
			math.IsNaN(*source.Utilization) || math.IsInf(*source.Utilization, 0) || *source.Utilization < 0 {
			continue
		}
		used := *source.Utilization
		quota := service.Quota{Window: pair.window, UsedPercent: &used, MeasuredAt: now.UnixMilli()}
		if source.ResetsAt != nil {
			if resetsAt, err := time.Parse(time.RFC3339Nano, *source.ResetsAt); err == nil {
				quota.ResetsAt = resetsAt.Unix()
			}
		}
		windows = append(windows, quota)
	}
	return windows
}

// read reads the plan limits of the host login and of every saved account,
// as ReadPlanUsage describes.
func (r planUsageReader) read(ctx context.Context) []service.AccountPlanUsage {
	var usages []service.AccountPlanUsage
	readHost := true
	if r.accounts != nil {
		snapshot := r.accounts.AccountsSnapshot()
		for _, account := range snapshot.Items {
			r.accounts.WithIdleIsolatedAccount(account.ID, func() {
				usages = append(usages, r.readSavedAccountUsage(ctx, account.ID))
			})
		}
		readHost = snapshot.ActiveAccountID == ""
	}
	if readHost {
		readHostLogin := func() {
			if !hostHasSubscriptionLogin(r.host) {
				return
			}
			windows, err := readClaudeUsage(ctx, "", r.host.Variables())
			usages = append(usages, service.AccountPlanUsage{Windows: windows, Err: err})
		}
		if r.accounts == nil {
			readHostLogin()
		} else {
			r.accounts.WithIdleHostLogin("", readHostLogin)
		}
	}
	return usages
}

// readSavedAccountUsage reads one saved account's plan in a private config
// directory, then offers a login the CLI refreshed to the account's vault
// record by the same rules as a run.
func (r planUsageReader) readSavedAccountUsage(ctx context.Context, accountID string) service.AccountPlanUsage {
	usage := service.AccountPlanUsage{AccountID: accountID}
	saved, _, err := r.accounts.CredentialForRun(rbac.ContextWithSystemActor(ctx), accountID)
	if err != nil {
		usage.Err = err
		return usage
	}
	root, home, err := prepareIsolatedClaudeHome("remote-claude-usage-*")
	if err != nil {
		usage.Err = fmt.Errorf("prepare Claude usage read: %w", err)
		return usage
	}
	defer os.RemoveAll(root)
	credentialPath := filepath.Join(home, ".credentials.json")
	configPath := filepath.Join(home, ".claude.json")
	if err := WriteAccountCredential(replaceCredentialFile, credentialPath, configPath, saved.Credential); err != nil {
		usage.Err = err
		return usage
	}

	usage.Windows, usage.Err = readClaudeUsage(ctx, home, r.host.Variables())
	if usage.Err == nil && len(usage.Windows) == 0 {
		usage.Err = errors.New("Claude did not report plan limits for this account")
	}

	if refreshed, err := readAccountCredential(credentialPath, configPath); err == nil {
		captureCtx, cancel := context.WithTimeout(context.Background(), r.credentialSyncTimeout)
		if err := r.accounts.CaptureRunCredential(captureCtx, saved, refreshed); err != nil {
			log.Printf("claude plan usage: keep refreshed login for account %s: %v", accountID, err)
		}
		cancel()
	}
	return usage
}
