// Package codex connects Remote to OpenAI's Codex CLI through the harness
// adapter contract: Adapter describes Codex's own harness, signed in with a
// ChatGPT subscription, and translates between it and Remote; the adapter
// bridge in integration/runner runs it. The app-server protocol, queries,
// handoff exports, and runtime model catalog here are shared with the
// harnesses that run Codex against other vendors' models (withcodex).
package codex

import (
	"context"
	"encoding/json"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Adapter is Codex's RemoteHarnessAdapter, which runs turns through
// `codex app-server`; its ContextExporter for handoffs; its Preparer,
// which refuses a login that is an API key; its QuotaReader for plan
// limits; its LimitResetter for the resets saved up on a plan; its
// CredentialChecker for the sign-in status; its AccountKeeper for saved accounts; and its
// HistoryImporter.
type Adapter struct{}

var (
	_ adapter.Multiplexer          = Adapter{}
	_ adapter.ConcurrentLogin      = Adapter{}
	_ adapter.RemoteHarnessAdapter = Adapter{}
	_ adapter.ContextExporter      = Adapter{}
	_ adapter.Preparer             = Adapter{}
	_ adapter.QuotaReader          = Adapter{}
	_ adapter.LimitResetter        = Adapter{}
	_ adapter.CredentialChecker    = Adapter{}
	_ adapter.AccountKeeper        = Adapter{}
	_ adapter.HistoryImporter      = Adapter{}
)

// Manifest returns Codex's manifest.
func (Adapter) Manifest() adapter.Manifest {
	return manifest()
}

// Launch starts the app server for run. The turn, its model, effort,
// policies, and instructions travel in the protocol's requests.
func (Adapter) Launch(run adapter.Run, _ adapter.LaunchContext) (adapter.LaunchSpec, error) {
	args, err := LaunchArgs(nil, run)
	if err != nil {
		return adapter.LaunchSpec{}, err
	}
	return adapter.LaunchSpec{Args: args}, nil
}

// NewRouter shares one app-server across independent project sessions.
func (Adapter) NewRouter() adapter.StreamRouter { return newServerRouter() }

// NewProtocol returns the app-server protocol of one run.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return NewProtocol(run, label)
}

// ClassifyFailure recognizes a missing or rejected login in what the app
// server said; the protocol types the other failures it reports.
func (Adapter) ClassifyFailure(failure adapter.Failure) error {
	return classifyFailure(failure)
}

// Capabilities lists Codex's models and collaboration modes through the
// app server, filling missing context windows from `codex debug models`,
// which stands in for the whole catalog, without modes, when the app
// server cannot list them.
func (Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	if login.Machine == nil {
		return fallbackCapabilities(), ErrNoMachine
	}
	return machineCapabilities(ctx, login.Machine)
}

// ExportContext reads or compacts a Codex thread for a handoff, or compacts
// incoming history on an isolated receiver thread, through the app server;
// see Export.
func (Adapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	if login.Machine == nil {
		return adapter.ContextExport{}, ErrNoMachine
	}
	return Export(ctx, login.Machine, req, label, nil)
}

// Prepare refuses a run whose login is an API key, which would bill the
// key instead of the subscription.
func (Adapter) Prepare(ctx context.Context, run adapter.Run, login adapter.Login) (adapter.Preparation, error) {
	if login.Machine != nil {
		if err := subscriptionLogin(ctx, login.Machine); err != nil {
			return adapter.Preparation{}, err
		}
	}
	return adapter.Preparation{Run: run}, nil
}

// ReadQuota asks the app server for the login's plan limits, as Codex's
// /status does; no turn is started, so a read spends none of the plan.
func (a Adapter) ReadQuota(ctx context.Context, login adapter.Login) ([]service.Quota, error) {
	limits, err := a.ReadPlanLimits(ctx, login)
	return limits.Windows, err
}

// ReadPlanLimits asks the app server for the login's plan limits and the
// resets saved up on the plan.
func (Adapter) ReadPlanLimits(ctx context.Context, login adapter.Login) (service.PlanLimits, error) {
	if login.Machine == nil {
		return service.PlanLimits{}, ErrNoMachine
	}
	return readPlanLimits(ctx, login.Machine)
}

// UseLimitReset asks the app server to use one of the plan's resets.
func (Adapter) UseLimitReset(ctx context.Context, login adapter.Login, request service.LimitResetRequest) (service.LimitResetOutcome, error) {
	if login.Machine == nil {
		return "", ErrNoMachine
	}
	return useLimitReset(ctx, login.Machine, request)
}

// CheckLogin reports whether the login's auth.json is a usable ChatGPT
// login: ErrNotSignedIn without one, and ErrCodexAPIKeyAuth for an API
// key.
func (Adapter) CheckLogin(ctx context.Context, login adapter.Login) error {
	if login.Machine == nil {
		return ErrNoMachine
	}
	content, err := login.Machine.ReadFile(ctx, credentialFile, 0)
	if err != nil {
		return adapter.ErrNotSignedIn
	}
	return checkCredential(content)
}

// ReadLogin returns the account's login: the whole auth.json, which holds
// one account's tokens and nothing else.
func (Adapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	return readLogin(files)
}

// WriteLogin returns auth.json holding login.
func (Adapter) WriteLogin(_ string, _ map[string][]byte, login json.RawMessage) (map[string][]byte, error) {
	if !jsonObject(login) {
		return nil, ErrNotALogin
	}
	return map[string][]byte{credentialFile: append([]byte(nil), login...)}, nil
}

// Renewal asks the app server to renew the private host login without a turn.
func (Adapter) Renewal(encoded json.RawMessage) (adapter.Renewal, bool) {
	var login struct {
		AuthMode string `json:"auth_mode"`
		Tokens   struct {
			RefreshToken string `json:"refresh_token"`
		} `json:"tokens"`
	}
	if json.Unmarshal(encoded, &login) != nil || login.AuthMode != "chatgpt" || login.Tokens.RefreshToken == "" {
		return adapter.Renewal{}, false
	}
	return adapter.Renewal{Run: func(ctx context.Context, m adapter.Machine) error {
		_, err := describeAccount(ctx, m)
		return err
	}}, true
}

// AccessOnly emits a ChatGPT login with the empty refresh field required
// by Codex's token format. Only the access token determines the expiry.
func (Adapter) AccessOnly(encoded json.RawMessage, validThrough time.Time) (json.RawMessage, bool) {
	var login struct {
		AuthMode    string `json:"auth_mode"`
		LastRefresh string `json:"last_refresh,omitempty"`
		Tokens      struct {
			IDToken      string `json:"id_token"`
			AccountID    string `json:"account_id"`
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"tokens"`
	}
	if json.Unmarshal(encoded, &login) != nil || login.AuthMode != "chatgpt" ||
		parseCodexToken(login.Tokens.AccessToken).ExpiresAt <= validThrough.Unix() {
		return nil, false
	}
	login.Tokens.RefreshToken = ""
	out, err := json.Marshal(login)
	return out, err == nil
}

// AccountIdentity returns the ChatGPT account and user login signs in as;
// see AccountIdentity.
func (Adapter) AccountIdentity(_ string, login json.RawMessage) map[string]string {
	return AccountIdentity(login)
}

// DescribeAccount asks the app server, refreshing the login, whether it is
// a ChatGPT login, and returns its email and plan.
func (Adapter) DescribeAccount(ctx context.Context, login adapter.Login) (adapter.AccountProfile, error) {
	if login.Machine == nil {
		return adapter.AccountProfile{}, ErrNoMachine
	}
	return describeAccount(ctx, login.Machine)
}

// SessionFiles returns where Codex keeps thread id's rollout: under
// sessions by date, or archived.
func (Adapter) SessionFiles(id string) []string {
	return []string{"sessions/*/*/*/rollout-*-" + id + ".jsonl", "archived_sessions/rollout-*-" + id + ".jsonl"}
}

// HistoryInput quotes another harness's history ahead of prompt, within
// the app server's limit for one turn.
func (Adapter) HistoryInput(history harness.History, prompt string) (string, string, error) {
	return HistoryInput(history, prompt)
}
