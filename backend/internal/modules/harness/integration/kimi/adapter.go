// Package kimi connects Remote to Moonshot's Kimi Code CLI (kimi) through
// the harness adapter contract: Adapter describes kimi and translates
// between it and Remote, and the adapter bridge in integration/runner runs
// it.
package kimi

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"time"

	output "github.com/futrx-com/remote.futrx.com/internal/core/output"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Adapter is kimi's RemoteHarnessAdapter, its ContextExporter for
// handoffs, its FailureReader for the errors Kimi keeps in its session
// record, and its AccountKeeper for saved accounts.
type Adapter struct{}

var (
	_ adapter.ConcurrentLogin      = Adapter{}
	_ adapter.RemoteHarnessAdapter = Adapter{}
	_ adapter.ContextExporter      = Adapter{}
	_ adapter.FailureReader        = Adapter{}
	_ adapter.AccountKeeper        = Adapter{}
)

// Manifest returns kimi's manifest.
func (Adapter) Manifest() adapter.Manifest {
	return manifest()
}

// Launch returns kimi's print-mode arguments for run: the prompt with -p,
// stream-json output, the model alias when it is safe, and --session to
// resume, or, for a new session in a project with platform instructions,
// --agent-file with Remote's project agent, which a project run always
// places. A prompt too large for one argument goes to kimi on stdin
// through printLauncher instead.
func (Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	req := run.Request
	req.Prompt = promptWithSkills(run.Message.Skills(), req.Prompt)
	args := []string{"-p", req.Prompt, "--output-format", "stream-json"}
	model := normalizeKimiModel(req.Model)
	if model == "" && req.ResumeID == "" {
		model, _ = run.Options.String(optionDefaultModel)
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	spec := adapter.LaunchSpec{}
	agent := projectAgent(req.Instructions.Platform)
	if at.Scope == adapter.ScopeProject && agent != nil {
		spec.Assets = append(spec.Assets, *agent)
	}
	if req.ResumeID != "" {
		args = append(args, "--session", req.ResumeID)
	} else if at.Scope == adapter.ScopeProject && agent != nil {
		args = append(args, "--agent-file", agent.Path)
	}
	if largePrompt(req.Prompt) {
		// The prompt leaves the arguments; printModule puts it back as -p.
		spec.Program = "sh"
		args = append([]string{"-c", printLauncher, binary, printModule}, args[2:]...)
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

// ClassifyFailure reads the diagnostic kimi printed on stderr: a full
// context window is service.ErrContextLimit, a missing login
// adapter.ErrNotSignedIn, a missing session before the turn started
// service.ErrSessionNotFound, a provider rate limit adapter.ErrRateLimited,
// and any other diagnostic ErrReported. Each carries kimi's message.
func (Adapter) ClassifyFailure(failure adapter.Failure) error {
	return classifyFailure(failure.Stderr, failure.Started)
}

// ReadFailure reads why a run failed from Kimi's session record when kimi
// printed only that the turn failed (unexplainedTurnFailure), as Kimi 2.10.0
// does for every provider error, such as an account whose plan has no Kimi
// Code. It finds the session the run resumed, or else the most recently
// updated session in the run's folder whose last turn failed, and maps the
// error of its last failed turn with codedFailure. It returns nil when
// there is nothing more to tell.
func (Adapter) ReadFailure(ctx context.Context, failure adapter.Failure, login adapter.Login) error {
	if login.Machine == nil {
		return nil
	}
	if first, _ := kimiDiagnostic(failure.Stderr); first != unexplainedTurnFailure {
		return nil
	}
	dir := failedSession(ctx, login.Machine, failure.Run.Request.ResumeID)
	if dir == "" {
		return nil
	}
	record, err := login.Machine.ReadFile(ctx, path.Join(dir, sessionWireRecord), 0)
	if err != nil {
		return nil
	}
	ending, ok := lastFailedTurn(record)
	if !ok {
		return nil
	}
	status, _ := ending.Error.Details["statusCode"].(float64)
	diagnostic := output.TruncateHead(ending.Error.Code+": "+ending.Error.Message, maxDiagnosticBytes)
	return codedFailure(ending.Error.Code, int(status), diagnostic)
}

// Capabilities reads kimi's model catalog from `kimi provider list --json`
// and its default model from `kimi provider list`. If the catalog cannot be
// read or decoded it returns the fallback catalog with a warning and the
// error; a failed default lookup only adds a warning.
func (Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	if login.Machine == nil {
		caps := fallbackCapabilities()
		caps.Warning = "Kimi capabilities could not be read from the CLI"
		return caps, fmt.Errorf("kimi capability discovery: %w", ErrNoMachine)
	}
	models, modelsErr := login.Machine.Output(ctx, "provider", "list", "--json")
	defaults, defaultsErr := login.Machine.Output(ctx, "provider", "list")
	if modelsErr != nil {
		caps := fallbackCapabilities()
		caps.Warning = "Kimi capabilities could not be read from the CLI"
		return caps, fmt.Errorf("kimi capability discovery: models: %w", modelsErr)
	}
	caps, err := parseProviderCatalog(models, string(defaults))
	if err != nil {
		fallback := fallbackCapabilities()
		fallback.Warning = "Kimi returned an unreadable provider catalog"
		return fallback, err
	}
	if defaultsErr != nil {
		caps.Warning = "Some Kimi capability defaults could not be read from the CLI"
	}
	return caps, nil
}

// ExportContext returns the model context of the session req resumes, for
// a handoff: over `kimi acp` it forks the session, compacts the fork unless
// req only reads context, and reads what the model sees through Kimi's own
// `kimi vis` view, deleting the fork afterwards. Errors say the export did
// not complete, and wrap service.ErrCompactionUnavailable when Kimi cannot
// fork or compact natively.
func (Adapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	if !req.Fork || req.ResumeID == "" || req.Prompt != "" {
		return adapter.ContextExport{}, ErrNoSourceSession
	}
	if req.NativeCheckpoint != "" {
		return adapter.ContextExport{}, fmt.Errorf("%w: Kimi cannot fork at a historical checkpoint", service.ErrCompactionUnavailable)
	}
	if login.Machine == nil {
		return adapter.ContextExport{}, ErrNoMachine
	}
	items, err := exportContext(ctx, login.Machine, req)
	if err != nil {
		return adapter.ContextExport{}, fmt.Errorf("Kimi did not complete its native compaction export: %w", err)
	}
	return adapter.ContextExport{Items: items}, nil
}

// ReadLogin returns the saved account's login the credential files hold:
// the whole credentials folder.
func (Adapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	return readLogin(files)
}

// WriteLogin returns files with login's credentials folder in their place.
func (Adapter) WriteLogin(_ string, files map[string][]byte, login json.RawMessage) (map[string][]byte, error) {
	return writeLogin(files, login)
}

// Renewal lets Kimi refresh its managed provider while listing models.
// No prompt or new session is involved.
func (Adapter) Renewal(_ json.RawMessage) (adapter.Renewal, bool) {
	return adapter.Renewal{Run: func(ctx context.Context, m adapter.Machine) error {
		_, err := m.Output(ctx, "provider", "list", "--json")
		return err
	}}, true
}

// AccessOnly rebuilds Kimi's regional files with usable access tokens only.
// Omit expires_in because it schedules early renewal halfway through the
// original token lifetime. Keep the absolute expiry.
func (Adapter) AccessOnly(encoded json.RawMessage, validThrough time.Time) (json.RawMessage, bool) {
	var login accountLogin
	if json.Unmarshal(encoded, &login) != nil {
		return nil, false
	}
	files := make(map[string][]byte)
	_, global := login.Files[globalLoginFile]
	for name, data := range login.Files {
		if global && name != globalLoginFile {
			continue
		}
		var token struct {
			AccessToken string `json:"access_token"`
			ExpiresAt   int64  `json:"expires_at"`
			Scope       string `json:"scope,omitempty"`
			TokenType   string `json:"token_type,omitempty"`
		}
		if !inCredentials(name) || json.Unmarshal(data, &token) != nil || token.AccessToken == "" {
			continue
		}
		if exp := int64(parseToken(token.AccessToken).Expires); exp > 0 && (token.ExpiresAt == 0 || exp < token.ExpiresAt) {
			token.ExpiresAt = exp
		}
		if token.ExpiresAt <= validThrough.Unix() {
			continue
		}
		access, err := json.Marshal(token)
		if err != nil {
			return nil, false
		}
		files[name] = access
	}
	if len(files) == 0 {
		return nil, false
	}
	out, err := json.Marshal(accountLogin{Files: files})
	return out, err == nil
}

// AccountIdentity returns the Kimi user login signs in as; see
// accountIdentity.
func (Adapter) AccountIdentity(_ string, login json.RawMessage) map[string]string {
	return accountIdentity(login)
}

// DescribeAccount checks the login in the login's home; see
// describeAccount.
func (Adapter) DescribeAccount(ctx context.Context, login adapter.Login) (adapter.AccountProfile, error) {
	if login.Machine == nil {
		return adapter.AccountProfile{}, ErrNoMachine
	}
	return describeAccount(ctx, login.Machine, time.Now())
}

// SessionFiles returns where Kimi keeps session id's record.
func (Adapter) SessionFiles(id string) []string {
	return []string{path.Join("sessions", "*", id, sessionWireRecord)}
}
