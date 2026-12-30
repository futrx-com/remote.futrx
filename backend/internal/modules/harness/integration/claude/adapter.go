// Package claude connects Remote to Anthropic's Claude Code CLI (claude)
// through the harness adapter contract: Adapter describes claude and
// translates between it and Remote, and the adapter bridge in
// integration/runner runs it.
package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Adapter is claude's RemoteHarnessAdapter; its ContextExporter for
// handoffs; its QuotaReader for plan limits; its CredentialChecker for the
// sign-in status; and its AccountKeeper for saved accounts.
type Adapter struct{}

var (
	_ adapter.ConcurrentLogin      = Adapter{}
	_ adapter.RemoteHarnessAdapter = Adapter{}
	_ adapter.ContextExporter      = Adapter{}
	_ adapter.QuotaReader          = Adapter{}
	_ adapter.CredentialChecker    = Adapter{}
	_ adapter.AccountKeeper        = Adapter{}
)

// Manifest returns claude's manifest.
func (Adapter) Manifest() adapter.Manifest {
	return manifest()
}

// Launch returns claude's headless stream-json arguments for run: plan mode
// or no permission prompts, the model, effort, Fast mode, the session to
// resume or fork, at a checkpoint when set, and the project's instructions
// appended to the system prompt, in a temporary file when they are too
// large for one argument; and the run's auto compaction rules as Claude
// Code's variables. The prompt goes on stdin. A checkpoint without a fork of
// a source session returns ErrCheckpointNeedsFork.
func (Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	req := run.Request
	if req.NativeCheckpoint != "" && (!req.Fork || req.ResumeID == "") {
		return adapter.LaunchSpec{}, ErrCheckpointNeedsFork
	}
	args, instructions := runArgs(req)
	spec := adapter.LaunchSpec{Env: append([]string{sandboxEnv}, autoCompactionEnv(run.Compaction.OrDefault().Auto)...)}
	id := req.Provider
	if id == "" {
		id = service.ProviderClaude
	}
	if wait, ok := run.Options.String(string(id) + backgroundWaitSuffix); ok {
		spec.Env = append(spec.Env, "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS="+wait)
	}
	if model, ok := run.Options.String(optionFallbackModel); ok {
		args = append(args, "--fallback-model", model)
	}
	if budget, ok := run.Options.Number(adapter.StandardMaxBudgetUSD); ok {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(budget, 'f', -1, 64))
	}
	if o := req.Overrides; o != nil {
		if req.ResumeID != "" || req.Fork || req.ExportsContext() {
			return adapter.LaunchSpec{}, adapter.ErrInvalidInput
		}
		args = append(args, "--safe-mode", "--no-session-persistence", "--disable-slash-commands", "--tools", "", "--strict-mcp-config", "--setting-sources", "")
		if o.SystemPrompt != "" {
			spec.TempFiles = []adapter.TempFile{{Name: instructionsFile, Content: []byte(o.SystemPrompt)}}
			args = append(args, "--system-prompt-file", at.TempDir+"/"+instructionsFile)
		}
		if len(o.Tools) > 0 {
			args = append(args, "--input-format", "stream-json", "--mcp-config", `{"mcpServers":{"app":{"type":"sdk","name":"app"}}}`, "--allowedTools", "mcp__app")
			spec.Env = append(spec.Env, "ENABLE_TOOL_SEARCH=false")
		}
	} else if instructions != "" {
		spec.TempFiles = []adapter.TempFile{{Name: instructionsFile, Content: []byte(instructions)}}
		args = append(args, "--append-system-prompt-file", at.TempDir+"/"+instructionsFile)
	}
	spec.Args = args
	return spec, nil
}

// NewProtocol returns the stream-json protocol of one run.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	req := run.Request
	req.Prompt = promptWithSkills(run.Message.Skills(), req.Prompt)
	return newProtocol(req)
}

// ClassifyFailure maps claude's failure to a typed error: before a turn
// started, the fork checkpoint or the resumed session the run named being
// missing is service.ErrNativeCheckpointUnavailable or
// service.ErrSessionNotFound; a missing login is adapter.ErrNotSignedIn, a
// full context window service.ErrContextLimit, and a usage limit
// adapter.ErrRateLimited.
func (Adapter) ClassifyFailure(failure adapter.Failure) error {
	return classifyFailure(failure)
}

// Capabilities reads claude's models from /model, resolving each
// selection's label, and its effort levels from /effort, or from --help
// when /effort fails. If the catalog cannot be read it returns the built-in
// catalog with a warning and the error; other gaps only set a warning.
func (Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	if login.Machine == nil {
		caps := buildCapabilities(fallbackModelCatalog(), nil)
		caps.Warning = "Claude model catalog could not be read from the CLI"
		return caps, fmt.Errorf("claude capability discovery: %w", ErrNoMachine)
	}
	return capabilities(ctx, login.Machine)
}

// ExportContext returns the native context of the session req forks, for
// a handoff. A read returns the session's transcript up to
// req.NativeCheckpoint without starting claude. A compaction forks the
// session, runs /compact in the fork with a PostCompact hook recording the
// summary, returns the compacted context with what the compaction spent and
// the plan limits claude reported, and deletes the fork. A missing
// transcript wraps service.ErrCompactionUnavailable, and a compaction a
// usage limit stopped service.ErrCompactionQuota.
func (Adapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	if !req.Fork || req.ResumeID == "" || req.Prompt != "" {
		return adapter.ContextExport{}, ErrNoSourceSession
	}
	if login.Machine == nil {
		return adapter.ContextExport{}, ErrNoMachine
	}
	return exportContext(ctx, login.Machine, req)
}

// ReadQuota asks claude for the login's plan limits through the get_usage
// control request its /usage screen is built from. No prompt is sent, so a
// read spends none of the plan; claude refreshes an expired login as a run
// would.
func (Adapter) ReadQuota(ctx context.Context, login adapter.Login) ([]service.Quota, error) {
	if login.Machine == nil {
		return nil, ErrNoMachine
	}
	return readUsage(ctx, login.Machine)
}

// CheckLogin reports whether the login's home holds a subscription login
// claude can still use: one with a refresh token, or an access token that
// has not expired.
func (Adapter) CheckLogin(ctx context.Context, login adapter.Login) error {
	if login.Machine == nil {
		return ErrNoMachine
	}
	return checkLogin(ctx, login.Machine)
}

// ReadLogin returns the one account's login the credential files hold: its
// subscription tokens and organization, and its oauthAccount profile.
// Other entries, such as MCP servers' tokens and project settings, stay
// with the home.
func (Adapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	return readLogin(files)
}

// WriteLogin returns the credential files with login in place of the
// account they held, keeping every other entry.
func (Adapter) WriteLogin(_ string, files map[string][]byte, login json.RawMessage) (map[string][]byte, error) {
	return writeLogin(files, login)
}

// Renewal uses Claude Code's noninteractive login exchange. Supply only the
// original scopes and keep the single-use token out of the command line.
func (Adapter) Renewal(encoded json.RawMessage) (adapter.Renewal, bool) {
	var login accountLogin
	var token struct {
		RefreshToken string   `json:"refreshToken"`
		Scopes       []string `json:"scopes"`
	}
	if json.Unmarshal(encoded, &login) != nil || json.Unmarshal(login.Credentials[oauthKey], &token) != nil ||
		token.RefreshToken == "" || len(token.Scopes) == 0 {
		return adapter.Renewal{}, false
	}
	return adapter.Renewal{
		Env: []string{"CLAUDE_CODE_OAUTH_REFRESH_TOKEN=" + token.RefreshToken, "CLAUDE_CODE_OAUTH_SCOPES=" + strings.Join(token.Scopes, " ")},
		Run: func(ctx context.Context, m adapter.Machine) error {
			_, err := m.Output(ctx, "auth", "login", "--claudeai")
			return err
		},
	}, true
}

// AccessOnly keeps Claude's subscription profile and scopes, but gives
// this CLI no way to renew the login in another home.
func (Adapter) AccessOnly(encoded json.RawMessage, validThrough time.Time) (json.RawMessage, bool) {
	var login accountLogin
	var token struct {
		AccessToken      string   `json:"accessToken"`
		ExpiresAt        int64    `json:"expiresAt"`
		Scopes           []string `json:"scopes,omitempty"`
		SubscriptionType string   `json:"subscriptionType,omitempty"`
		RateLimitTier    string   `json:"rateLimitTier,omitempty"`
	}
	if json.Unmarshal(encoded, &login) != nil || json.Unmarshal(login.Credentials[oauthKey], &token) != nil ||
		token.AccessToken == "" || token.ExpiresAt <= validThrough.UnixMilli() {
		return nil, false
	}
	access, err := json.Marshal(token)
	if err != nil {
		return nil, false
	}
	credentials := map[string]json.RawMessage{oauthKey: access}
	if org, ok := login.Credentials[organizationKey]; ok {
		credentials[organizationKey] = org
	}
	out, err := json.Marshal(accountLogin{Credentials: credentials, OAuthAccount: login.OAuthAccount})
	return out, err == nil
}

// AccountIdentity returns the account login signs in as, from its
// oauthAccount profile: the stable account UUID, or the lowercased email
// when the profile has no UUID.
func (Adapter) AccountIdentity(_ string, login json.RawMessage) map[string]string {
	return accountIdentity(login)
}

// DescribeAccount asks `claude auth status` in the login's home whether it
// is a usable subscription login, and returns its email and plan.
func (Adapter) DescribeAccount(ctx context.Context, login adapter.Login) (adapter.AccountProfile, error) {
	if login.Machine == nil {
		return adapter.AccountProfile{}, ErrNoMachine
	}
	return describeAccount(ctx, login.Machine)
}

// SessionFiles returns where claude keeps session id's transcript.
func (Adapter) SessionFiles(id string) []string {
	return []string{"projects/*/" + id + ".jsonl"}
}
