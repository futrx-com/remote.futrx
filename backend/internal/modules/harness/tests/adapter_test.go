package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// adapterErrAPIKeyLogin is the example CLI's refusal of an API-key login.
var adapterErrAPIKeyLogin = errors.New("acme is signed in with an API key")

// adapterExampleAdapter is a complete adapter for an imaginary CLI that speaks a
// two-way JSON-lines protocol. It shows what an integration writes: a
// manifest, launch arguments, a protocol, failure mapping, discovery through
// a two-way probe, a context export that reads session files, a login
// check, and the saved accounts' logins.
type adapterExampleAdapter struct{}

// adapterExampleProtocol is the per-process state of adapterExampleAdapter's protocol.
type adapterExampleProtocol struct {
	req service.RunRequest
}

// adapterModelProbe is the protocol of a capability probe: a handshake, then one
// models request, then the input closes.
type adapterModelProbe struct {
	models []string
}

// adapterExampleLine is one message the imaginary CLI prints.
type adapterExampleLine struct {
	Type    string   `json:"type"`
	Session string   `json:"session"`
	Turn    string   `json:"turn"`
	Text    string   `json:"text"`
	ID      string   `json:"id"`
	State   string   `json:"state"`
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Models  []string `json:"models"`
}

// adapterFakeMachine is a Machine with files in memory and a scripted CLI that
// answers each line written to it, and each one-shot command.
type adapterFakeMachine struct {
	files    map[string]string
	answer   func(write string) []string
	args     []string
	outputs  func(args []string) ([]byte, error)
	commands [][]string
}

// adapterExamplePlugin is one plugin as the imaginary CLI prints it.
type adapterExamplePlugin struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Source  string `json:"source"`
	Enabled bool   `json:"enabled"`
}

// adapterBareAdapter has only the required methods, around any manifest.
type adapterBareAdapter struct {
	manifest adapter.Manifest
}

// Manifest returns the imaginary CLI's manifest; it cannot steer a turn. It
// loads MCP servers of both transports and manages its plugins. Its options
// are two standard controls, two of its own, and a secret.
func (adapterExampleAdapter) Manifest() adapter.Manifest {
	manifest := adapterDeviceCodeManifest()
	manifest.Features.Turns.Steering = false
	manifest.MCP = adapter.MCPSupport{Transports: []adapter.MCPTransport{adapter.MCPStdio, adapter.MCPHTTP}}
	manifest.Input = adapter.InputSupport{
		Parts:       []adapter.PartKind{adapter.PartImage, adapter.PartFile, adapter.PartSkill, adapter.PartCommand},
		MediaTypes:  []string{"image/png", "image/jpeg", "application/pdf"},
		MaxBytes:    5 << 20,
		FilesOnDisk: true,
		Commands:    []string{"compact"},
	}
	manifest.Extensions = adapter.ExtensionSupport{Kinds: []adapter.ExtensionKind{adapter.ExtensionPlugin}}
	one := 1.0
	manifest.Options = adapter.OptionSet{
		{ID: "acme.github_token", Label: "GitHub token", Type: adapter.OptionSecret, EnvVar: "GITHUB_TOKEN"},
		{ID: adapter.StandardSystemPrompt, Label: "System prompt", Type: adapter.OptionText, SessionBound: true},
		{ID: adapter.StandardMaxTurns, Label: "Max turns", Type: adapter.OptionNumber, Min: &one},
		{ID: "acme.verbose", Label: "Verbose logs", Type: adapter.OptionBool},
		{
			ID: "acme.sandbox", Label: "Sandbox", Type: adapter.OptionChoice,
			Choices: []adapter.Choice{{Value: "read-only", Label: "Read only"}, {Value: "workspace-write", Label: "Workspace"}},
			Default: json.RawMessage(`"workspace-write"`),
		},
	}
	return manifest
}

// Launch returns the session-mode arguments, resuming the request's session,
// with a flag for each option that has a value.
func (adapterExampleAdapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	args := []string{"serve", "--stdio", "--cwd", at.WorkDir}
	if run.Request.ResumeID != "" {
		args = append(args, "--resume", run.Request.ResumeID)
	}
	if prompt, ok := run.Options.String(adapter.StandardSystemPrompt); ok {
		args = append(args, "--system-prompt", prompt)
	}
	if turns, ok := run.Options.Number(adapter.StandardMaxTurns); ok {
		args = append(args, "--max-turns", strconv.Itoa(int(turns)))
	}
	if verbose, _ := run.Options.Bool("acme.verbose"); verbose {
		args = append(args, "--verbose")
	}
	if sandbox, ok := run.Options.String("acme.sandbox"); ok {
		args = append(args, "--sandbox", sandbox)
	}
	if variable, ok := run.Options.Secret("acme.github_token"); ok {
		args = append(args, "--github-token-env", variable)
	}
	spec := adapter.LaunchSpec{Args: args}
	if len(run.MCPServers) > 0 {
		config, err := adapterExampleMCPConfig(run.MCPServers)
		if err != nil {
			return adapter.LaunchSpec{}, err
		}
		spec.TempFiles = []adapter.TempFile{{Name: "mcp.json", Content: config}}
		spec.Args = append(spec.Args, "--mcp-config", path.Join(at.TempDir, "mcp.json"))
	}
	return spec, nil
}

// ListExtensions returns the plugins `acme plugin list --json` prints.
func (adapterExampleAdapter) ListExtensions(ctx context.Context, login adapter.Login) ([]adapter.Extension, error) {
	output, err := login.Machine.Output(ctx, "plugin", "list", "--json")
	if err != nil {
		return nil, err
	}
	var plugins []adapterExamplePlugin
	if err := json.Unmarshal(output, &plugins); err != nil {
		return nil, err
	}
	extensions := make([]adapter.Extension, 0, len(plugins))
	for _, plugin := range plugins {
		extensions = append(extensions, plugin.extension())
	}
	return extensions, nil
}

// InstallExtension installs a plugin from source with `acme plugin install`.
func (adapterExampleAdapter) InstallExtension(ctx context.Context, login adapter.Login, kind adapter.ExtensionKind, source string) (adapter.Extension, error) {
	if kind != adapter.ExtensionPlugin {
		return adapter.Extension{}, errors.New("acme manages only plugins")
	}
	output, err := login.Machine.Output(ctx, "plugin", "install", source, "--json")
	if err != nil {
		return adapter.Extension{}, err
	}
	var plugin adapterExamplePlugin
	if err := json.Unmarshal(output, &plugin); err != nil {
		return adapter.Extension{}, err
	}
	return plugin.extension(), nil
}

// RemoveExtension uninstalls a plugin.
func (adapterExampleAdapter) RemoveExtension(ctx context.Context, login adapter.Login, _ adapter.ExtensionKind, id string) error {
	_, err := login.Machine.Output(ctx, "plugin", "uninstall", id)
	return err
}

// SetExtensionEnabled enables or disables a plugin.
func (adapterExampleAdapter) SetExtensionEnabled(ctx context.Context, login adapter.Login, _ adapter.ExtensionKind, id string, enabled bool) error {
	command := "disable"
	if enabled {
		command = "enable"
	}
	_, err := login.Machine.Output(ctx, "plugin", command, id)
	return err
}

// adapterExampleMCPConfig writes servers in the imaginary CLI's config format. A
// secret becomes a ${VARIABLE} reference, which the CLI expands from its
// environment; its value never reaches the file.
func adapterExampleMCPConfig(servers adapter.MCPServers) ([]byte, error) {
	settings := func(list []adapter.MCPSetting) map[string]string {
		out := map[string]string{}
		for _, setting := range list {
			out[setting.Name] = setting.Value
			if setting.FromEnv != "" {
				out[setting.Name] = "${" + setting.FromEnv + "}"
			}
		}
		return out
	}
	entries := map[string]any{}
	for _, server := range servers {
		switch server.Transport {
		case adapter.MCPStdio:
			entries[server.Name] = map[string]any{"type": "stdio", "command": server.Command, "args": server.Args, "env": settings(server.Env)}
		case adapter.MCPHTTP:
			entries[server.Name] = map[string]any{"type": "http", "url": server.URL, "headers": settings(server.Headers)}
		}
	}
	return json.Marshal(map[string]any{"mcpServers": entries})
}

// extension returns p as an Extension.
func (p adapterExamplePlugin) extension() adapter.Extension {
	return adapter.Extension{Kind: adapter.ExtensionPlugin, ID: p.ID, Label: p.ID, Version: p.Version, Source: p.Source, Enabled: p.Enabled}
}

// NewProtocol returns the protocol state of one process.
func (adapterExampleAdapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return &adapterExampleProtocol{req: run.Request}
}

// ClassifyFailure recognizes a sign-in error on stderr, and a missing
// session only when the CLI refused the input before a turn began.
func (adapterExampleAdapter) ClassifyFailure(failure adapter.Failure) error {
	switch {
	case strings.Contains(failure.Stderr, "please log in"):
		return adapter.ErrNotSignedIn
	case !failure.Started && failure.Event != nil && strings.HasPrefix(failure.Event.Message, "no session"):
		return service.ErrSessionNotFound
	default:
		return nil
	}
}

// Capabilities asks the CLI for its models over the two-way protocol.
func (adapterExampleAdapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	fallback := service.Capabilities{Provider: "acme", Source: service.CapabilitySourceFallback, Warning: "models unavailable"}
	if login.Machine == nil {
		return fallback, errors.New("acme: nowhere to run")
	}
	probe := &adapterModelProbe{}
	if err := login.Machine.Converse(ctx, probe, "serve", "--stdio"); err != nil {
		return fallback, err
	}
	caps := service.Capabilities{Provider: "acme", Source: service.CapabilitySourceLive}
	for _, id := range probe.models {
		caps.Models = append(caps.Models, service.ModelCapability{ID: id, Label: id})
	}
	return caps, nil
}

// ExportContext returns the saved session's transcript lines as a JSON array.
func (adapterExampleAdapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	matches, err := login.Machine.Glob(ctx, "sessions/*/"+req.ResumeID+".jsonl")
	if err != nil {
		return adapter.ContextExport{}, err
	}
	if len(matches) != 1 {
		return adapter.ContextExport{}, service.ErrCompactionUnavailable
	}
	content, err := login.Machine.ReadFile(ctx, matches[0], 0)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	items := []json.RawMessage{}
	for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
		items = append(items, json.RawMessage(line))
	}
	encoded, err := json.Marshal(items)
	return adapter.ContextExport{Items: encoded}, err
}

// CheckLogin refuses a missing login and an API-key login.
func (adapterExampleAdapter) CheckLogin(ctx context.Context, login adapter.Login) error {
	content, err := login.Machine.ReadFile(ctx, "auth.json", 0)
	if err != nil {
		return adapter.ErrNotSignedIn
	}
	if strings.Contains(string(content), `"mode":"apikey"`) {
		return adapterErrAPIKeyLogin
	}
	return nil
}

// ReadLogin returns auth.json's token, the one account's login it holds.
func (adapterExampleAdapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	var login struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(files["auth.json"], &login) != nil || login.Token == "" {
		return nil, adapter.ErrNotSignedIn
	}
	return json.Marshal(login.Token)
}

// WriteLogin replaces auth.json with the account's token.
func (adapterExampleAdapter) WriteLogin(_ string, _ map[string][]byte, login json.RawMessage) (map[string][]byte, error) {
	var token string
	if json.Unmarshal(login, &token) != nil || token == "" {
		return nil, errors.New("not an acme login")
	}
	content, err := json.Marshal(map[string]string{"token": token})
	return map[string][]byte{"auth.json": content}, err
}

// AccountIdentity reads the account from the token, "<account>.<secret>".
func (adapterExampleAdapter) AccountIdentity(_ string, login json.RawMessage) map[string]string {
	var token string
	if json.Unmarshal(login, &token) != nil {
		return nil
	}
	account, _, ok := strings.Cut(token, ".")
	if !ok || account == "" {
		return nil
	}
	return map[string]string{"account": account}
}

// DescribeAccount asks `acme whoami` for the login's email and plan.
func (adapterExampleAdapter) DescribeAccount(ctx context.Context, login adapter.Login) (adapter.AccountProfile, error) {
	output, err := login.Machine.Output(ctx, "whoami")
	if err != nil {
		return adapter.AccountProfile{}, err
	}
	email, plan, _ := strings.Cut(strings.TrimSpace(string(output)), " ")
	return adapter.AccountProfile{Email: email, Plan: plan}, nil
}

// SessionFiles names the transcript of session id.
func (adapterExampleAdapter) SessionFiles(id string) []string {
	return []string{"sessions/*/" + id + ".jsonl"}
}

// Start writes the handshake.
func (p *adapterExampleProtocol) Start() (adapter.Output, error) {
	return adapter.Output{Writes: [][]byte{[]byte(`{"op":"hello"}` + "\n")}}, nil
}

// Decode turns one CLI line into events.
func (p *adapterExampleProtocol) Decode(line []byte) (adapter.Output, error) {
	var message adapterExampleLine
	if err := json.Unmarshal(line, &message); err != nil {
		return adapter.Output{}, err
	}
	var event adapter.Event
	switch message.Type {
	case "ready":
		event = adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: message.Session}
	case "start":
		event = adapter.Event{Kind: adapter.EventTurnStarted, TurnID: message.Turn}
	case "text":
		event = adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventAssistantTextDelta, Text: message.Text}}
	case "job":
		event = adapter.Event{Kind: adapter.EventJobStarted, JobID: message.ID}
		if message.State == "finished" {
			event.Kind = adapter.EventJobFinished
		}
	case "ask":
		event = adapter.Event{Kind: adapter.EventInteractionRequested, Interaction: &adapter.Interaction{ID: message.ID, Method: "approval"}}
	case "done":
		event = adapter.Event{Kind: adapter.EventTurnCompleted, TurnID: message.Turn, Interrupted: message.State == "interrupted"}
	case "error":
		event = adapter.Event{Kind: adapter.EventFailed, Message: message.Message}
		if message.Code == "context" {
			event.Err = service.ErrContextLimit
		}
	default:
		return adapter.Output{}, nil
	}
	return adapter.Output{Events: []adapter.Event{event}}, nil
}

// Send turns platform input into requests: a command becomes its own
// request, and a turn carries its text and the paths of its images.
// Steering is not supported.
func (p *adapterExampleProtocol) Send(input adapter.Input) (adapter.Output, error) {
	var request any
	switch input.Kind {
	case adapter.InputTurn:
		if parts := input.Message.Parts; len(parts) == 1 && parts[0].Kind == adapter.PartCommand {
			request = map[string]string{"op": parts[0].Name}
			break
		}
		turn := map[string]any{"op": "turn", "prompt": input.Message.Text(), "model": p.req.Model}
		var images []string
		for _, part := range input.Message.Parts {
			if part.Kind == adapter.PartImage {
				images = append(images, part.Path)
			}
		}
		if len(images) > 0 {
			turn["images"] = images
		}
		request = turn
	case adapter.InputAnswer:
		request = map[string]any{"op": "answer", "id": input.Answer.ID, "result": input.Answer.Result}
	case adapter.InputInterrupt:
		request = map[string]string{"op": "interrupt"}
	default:
		return adapter.Output{}, adapter.ErrInputUnsupported
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return adapter.Output{}, err
	}
	return adapter.Output{Writes: [][]byte{append(encoded, '\n')}}, nil
}

// Start writes the handshake.
func (p *adapterModelProbe) Start() (adapter.Output, error) {
	return adapter.Output{Writes: [][]byte{[]byte(`{"op":"hello"}` + "\n")}}, nil
}

// Decode asks for the models once the CLI is ready, then keeps them and
// closes the input.
func (p *adapterModelProbe) Decode(line []byte) (adapter.Output, error) {
	var message adapterExampleLine
	if err := json.Unmarshal(line, &message); err != nil {
		return adapter.Output{}, err
	}
	switch message.Type {
	case "ready":
		return adapter.Output{Writes: [][]byte{[]byte(`{"op":"models"}` + "\n")}}, nil
	case "models":
		p.models = message.Models
		return adapter.Output{CloseInput: true}, nil
	default:
		return adapter.Output{}, nil
	}
}

// Send refuses input; a probe takes none.
func (p *adapterModelProbe) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// Home returns the CLI home.
func (m *adapterFakeMachine) Home() string { return "/root/.acme" }

// WorkDir returns the folder commands start in.
func (m *adapterFakeMachine) WorkDir() string { return "/workspace" }

// Output records the command and returns what outputs scripts for it.
func (m *adapterFakeMachine) Output(_ context.Context, args ...string) ([]byte, error) {
	m.commands = append(m.commands, args)
	if m.outputs == nil {
		return nil, errors.New("adapterFakeMachine.Output is not scripted")
	}
	return m.outputs(args)
}

// CombinedOutput is Output, for these tests.
func (m *adapterFakeMachine) CombinedOutput(ctx context.Context, args ...string) ([]byte, error) {
	return m.Output(ctx, args...)
}

// Converse drives protocol against the scripted CLI until the protocol
// closes the input, and fails when the CLI has nothing more to say first.
func (m *adapterFakeMachine) Converse(_ context.Context, protocol adapter.Protocol, args ...string) error {
	m.args = args
	output, err := protocol.Start()
	if err != nil {
		return err
	}
	pending, closed := output.Writes, output.CloseInput
	for len(pending) > 0 && !closed {
		write := string(pending[0])
		pending = pending[1:]
		for _, line := range m.answer(write) {
			output, err := protocol.Decode([]byte(line))
			if err != nil {
				return err
			}
			pending, closed = append(pending, output.Writes...), closed || output.CloseInput
		}
	}
	if !closed {
		return errors.New("acme exited before the protocol finished")
	}
	return nil
}

// ReadFile returns a file's contents from offset on.
func (m *adapterFakeMachine) ReadFile(_ context.Context, name string, offset int64) ([]byte, error) {
	content, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(content[offset:]), nil
}

// Glob returns the sorted file names matching pattern.
func (m *adapterFakeMachine) Glob(_ context.Context, pattern string) ([]string, error) {
	var matches []string
	for name := range m.files {
		if ok, _ := path.Match(pattern, name); ok {
			matches = append(matches, name)
		}
	}
	slices.Sort(matches)
	return matches, nil
}

// Remove deletes a file.
func (m *adapterFakeMachine) Remove(_ context.Context, name string) error {
	delete(m.files, name)
	return nil
}

// PrivateDir returns a fixed folder.
func (m *adapterFakeMachine) PrivateDir(context.Context) (string, func(), error) {
	return "/tmp/acme-private", func() {}, nil
}

// WriteFile stores a file in the fixed private folder.
func (m *adapterFakeMachine) WriteFile(_ context.Context, name string, data []byte) error {
	if !strings.HasPrefix(name, "/tmp/acme-private/") {
		return adapter.ErrOutsideHome
	}
	m.files[name] = string(data)
	return nil
}

// Link is not used.
func (m *adapterFakeMachine) Link(context.Context, string, string) error {
	return errors.New("adapterFakeMachine.Link is not scripted")
}

// Fetch is not used.
func (m *adapterFakeMachine) Fetch(context.Context, string, map[string]string) ([]byte, error) {
	return nil, errors.New("adapterFakeMachine.Fetch is not scripted")
}

// Manifest returns the manifest.
func (a adapterBareAdapter) Manifest() adapter.Manifest { return a.manifest }

// Launch returns no arguments.
func (adapterBareAdapter) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{}, nil
}

// NewProtocol returns the example protocol.
func (adapterBareAdapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return &adapterExampleProtocol{req: run.Request}
}

// ClassifyFailure recognizes nothing.
func (adapterBareAdapter) ClassifyFailure(adapter.Failure) error { return nil }

// Capabilities returns an empty catalog.
func (adapterBareAdapter) Capabilities(context.Context, adapter.Login) (service.Capabilities, error) {
	return service.Capabilities{}, nil
}

// adapterQuotaAdapter implements QuotaReader around any manifest.
type adapterQuotaAdapter struct{ adapterBareAdapter }

// ReadQuota returns no windows.
func (adapterQuotaAdapter) ReadQuota(context.Context, adapter.Login) ([]service.Quota, error) {
	return nil, nil
}

// adapterExtensionAdapter implements ExtensionManager around any manifest.
type adapterExtensionAdapter struct{ adapterBareAdapter }

// ListExtensions returns none.
func (adapterExtensionAdapter) ListExtensions(context.Context, adapter.Login) ([]adapter.Extension, error) {
	return nil, nil
}

// InstallExtension installs nothing.
func (adapterExtensionAdapter) InstallExtension(context.Context, adapter.Login, adapter.ExtensionKind, string) (adapter.Extension, error) {
	return adapter.Extension{}, nil
}

// RemoveExtension removes nothing.
func (adapterExtensionAdapter) RemoveExtension(context.Context, adapter.Login, adapter.ExtensionKind, string) error {
	return nil
}

// SetExtensionEnabled changes nothing.
func (adapterExtensionAdapter) SetExtensionEnabled(context.Context, adapter.Login, adapter.ExtensionKind, string, bool) error {
	return nil
}

// adapterKeeperAdapter implements AccountKeeper around any manifest, with
// the example's logins.
type adapterKeeperAdapter struct{ adapterBareAdapter }

// ReadLogin reads the example's login.
func (adapterKeeperAdapter) ReadLogin(method string, files map[string][]byte) (json.RawMessage, error) {
	return adapterExampleAdapter{}.ReadLogin(method, files)
}

// WriteLogin writes the example's login.
func (adapterKeeperAdapter) WriteLogin(method string, files map[string][]byte, login json.RawMessage) (map[string][]byte, error) {
	return adapterExampleAdapter{}.WriteLogin(method, files, login)
}

// AccountIdentity reads the example's account.
func (adapterKeeperAdapter) AccountIdentity(method string, login json.RawMessage) map[string]string {
	return adapterExampleAdapter{}.AccountIdentity(method, login)
}

// DescribeAccount describes every login as one account.
func (adapterKeeperAdapter) DescribeAccount(context.Context, adapter.Login) (adapter.AccountProfile, error) {
	return adapter.AccountProfile{Email: "ana@example.com"}, nil
}

// SessionFiles names the example's transcripts.
func (adapterKeeperAdapter) SessionFiles(id string) []string {
	return adapterExampleAdapter{}.SessionFiles(id)
}

// adapterKeyAdapter implements KeyValidator around any manifest.
type adapterKeyAdapter struct{ adapterBareAdapter }

// ValidateKeyFormat accepts any keys.
func (adapterKeyAdapter) ValidateKeyFormat(string, map[string]string) error { return nil }

// ValidateKey accepts any keys.
func (adapterKeyAdapter) ValidateKey(context.Context, string, map[string]string) error { return nil }

// adapterCheckedKeyAdapter is a key adapter that also checks logins.
type adapterCheckedKeyAdapter struct{ adapterKeyAdapter }

// CheckLogin accepts any login.
func (adapterCheckedKeyAdapter) CheckLogin(context.Context, adapter.Login) error { return nil }

// adapterPlatformRun is the part of the platform's process loop this test needs:
// it hands input and stdout lines to the protocol and the lifecycle, and
// collects what would be written to stdin.
type adapterPlatformRun struct {
	t         *testing.T
	protocol  adapter.Protocol
	lifecycle *adapter.Lifecycle
	stdin     []string
}

// adapterNewPlatformRun starts a run of a for req, as the platform would after
// spawning the process.
func adapterNewPlatformRun(t *testing.T, a adapter.RemoteHarnessAdapter, req service.RunRequest) *adapterPlatformRun {
	t.Helper()
	run := &adapterPlatformRun{t: t, protocol: a.NewProtocol(adapter.Run{Request: req}), lifecycle: adapter.NewLifecycle(a.Manifest().Features.Turns)}
	output, err := run.protocol.Start()
	if err != nil {
		t.Fatalf("Start() = %v", err)
	}
	run.apply(output)
	return run
}

// send passes input through Allow, the protocol, and Sent.
func (r *adapterPlatformRun) send(input adapter.Input) error {
	if err := r.lifecycle.Allow(input); err != nil {
		return err
	}
	output, err := r.protocol.Send(input)
	if err != nil {
		return err
	}
	r.apply(output)
	return r.lifecycle.Sent(input)
}

// read feeds stdout lines to the protocol.
func (r *adapterPlatformRun) read(lines ...string) {
	r.t.Helper()
	for _, line := range lines {
		output, err := r.protocol.Decode([]byte(line))
		if err != nil {
			r.t.Fatalf("Decode(%s) = %v", line, err)
		}
		r.apply(output)
	}
}

// apply records writes and feeds events to the lifecycle.
func (r *adapterPlatformRun) apply(output adapter.Output) {
	r.t.Helper()
	for _, write := range output.Writes {
		r.stdin = append(r.stdin, string(write))
	}
	for _, event := range output.Events {
		if _, err := r.lifecycle.Observe(event); err != nil {
			r.t.Fatalf("Observe(%s) = %v", event.Kind, err)
		}
	}
}

// TestAdapterValidateChecksFeaturesAgainstInterfaces checks that a manifest's
// claims and an adapter's optional interfaces must agree in both directions.
func TestAdapterValidateChecksFeaturesAgainstInterfaces(t *testing.T) {
	withQuota := adapterDeviceCodeManifest()
	withQuota.Features.Platform.Quota = true
	noExport := adapterDeviceCodeManifest()
	noExport.Features.Handoff = adapter.HandoffFeatures{}
	noExport.Auth.Methods[0].SavedAccounts = false
	withAccounts := noExport
	withAccounts.Auth = adapter.Auth{Methods: slices.Clone(noExport.Auth.Methods)}
	withAccounts.Auth.Methods[0].SavedAccounts = true
	withPlugins := noExport
	withPlugins.Extensions = adapter.ExtensionSupport{Kinds: []adapter.ExtensionKind{adapter.ExtensionPlugin}}

	cases := map[string]struct {
		harness adapter.RemoteHarnessAdapter
		want    error
	}{
		"complete example":          {adapterExampleAdapter{}, nil},
		"nil adapter":               {nil, adapter.ErrInvalidManifest},
		"invalid manifest":          {adapterBareAdapter{adapter.Manifest{}}, adapter.ErrInvalidManifest},
		"compaction without export": {adapterBareAdapter{adapterDeviceCodeManifest()}, adapter.ErrFeatureMismatch},
		"quota without reader":      {adapterBareAdapter{withQuota}, adapter.ErrFeatureMismatch},
		"reader without quota":      {adapterQuotaAdapter{adapterBareAdapter{noExport}}, adapter.ErrFeatureMismatch},
		"quota with reader": {adapterQuotaAdapter{adapterBareAdapter{func() adapter.Manifest {
			m := noExport
			m.Features.Platform.Quota = true
			return m
		}()}}, nil},
		"resets without resetter": {adapterQuotaAdapter{adapterBareAdapter{func() adapter.Manifest {
			m := noExport
			m.Features.Platform.Quota, m.Features.Platform.LimitResets = true, true
			return m
		}()}}, adapter.ErrFeatureMismatch},
		"resets without quota": {adapterBareAdapter{func() adapter.Manifest {
			m := noExport
			m.Features.Platform.LimitResets = true
			return m
		}()}, adapter.ErrInvalidManifest},
		"extensions without manager": {adapterBareAdapter{withPlugins}, adapter.ErrFeatureMismatch},
		"manager without extensions": {adapterExtensionAdapter{adapterBareAdapter{noExport}}, adapter.ErrFeatureMismatch},
		"manager with extensions":    {adapterExtensionAdapter{adapterBareAdapter{withPlugins}}, nil},
		"key without validator":      {adapterBareAdapter{adapterKeyManifestWithout(adapter.HandoffFeatures{})}, adapter.ErrFeatureMismatch},
		"key with validator":         {adapterKeyAdapter{adapterBareAdapter{adapterKeyManifestWithout(adapter.HandoffFeatures{})}}, nil},
		"validator without key":      {adapterKeyAdapter{adapterBareAdapter{noExport}}, adapter.ErrFeatureMismatch},
		"login check on api key":     {adapterCheckedKeyAdapter{adapterKeyAdapter{adapterBareAdapter{adapterKeyManifestWithout(adapter.HandoffFeatures{})}}}, adapter.ErrFeatureMismatch},
		"accounts without keeper":    {adapterBareAdapter{withAccounts}, adapter.ErrFeatureMismatch},
		"keeper without accounts":    {adapterKeeperAdapter{adapterBareAdapter{noExport}}, adapter.ErrFeatureMismatch},
		"keeper with accounts":       {adapterKeeperAdapter{adapterBareAdapter{withAccounts}}, nil},
	}
	for name, tc := range cases {
		err := adapter.Validate(tc.harness)
		if (tc.want == nil && err != nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: Validate() = %v, want %v", name, err, tc.want)
		}
	}
}

// adapterKeyManifestWithout returns adapterKeyManifest with handoff in place of its
// handoff features.
func adapterKeyManifestWithout(handoff adapter.HandoffFeatures) adapter.Manifest {
	manifest := adapterKeyManifest()
	manifest.Features.Handoff = handoff
	return manifest
}

// TestAdapterExampleAdapterRunsSessionWithBackgroundJob drives the example through
// a user turn that needs an approval and leaves a job running, then the
// agent turn the job starts, as the platform would.
func TestAdapterExampleAdapterRunsSessionWithBackgroundJob(t *testing.T) {
	a := adapterExampleAdapter{}
	req := service.RunRequest{Prompt: "deploy", Model: "acme-1", ResumeID: "s0"}
	spec, err := a.Launch(adapter.Run{Request: req}, adapter.LaunchContext{Scope: adapter.ScopeProject, WorkDir: "/workspace", Home: "/root/.acme"})
	if err != nil || spec.Validate(a.Manifest(), adapter.Run{Request: req}) != nil {
		t.Fatalf("Launch() = %+v, %v", spec, err)
	}
	if !slices.Contains(spec.Args, "--resume") {
		t.Fatalf("Args = %v, want --resume", spec.Args)
	}

	run := adapterNewPlatformRun(t, a, req)
	run.read(`{"type":"ready","session":"s1"}`)
	if err := run.send(adapter.Input{Kind: adapter.InputTurn, Message: adapter.TextMessage(req.Prompt)}); err != nil {
		t.Fatalf("send(turn) = %v", err)
	}
	if err := run.send(adapter.Input{Kind: adapter.InputSteer, Message: adapter.TextMessage("faster")}); !errors.Is(err, adapter.ErrInputUnsupported) {
		t.Fatalf("send(steer) = %v, want ErrInputUnsupported", err)
	}
	run.read(
		`{"type":"start","turn":"t1"}`,
		`{"type":"ask","id":"a1"}`,
	)
	if err := run.send(adapter.Input{Kind: adapter.InputAnswer, Answer: service.InteractionResponse{ID: "a1", Result: json.RawMessage(`true`)}}); err != nil {
		t.Fatalf("send(answer) = %v", err)
	}
	run.read(
		`{"type":"job","id":"deploy","state":"started"}`,
		`{"type":"text","text":"Deploy started."}`,
		`{"type":"done","turn":"t1"}`,
	)
	if run.lifecycle.State() != adapter.StateBackground || run.lifecycle.Settled() {
		t.Fatalf("after the user turn: state %s, settled %v", run.lifecycle.State(), run.lifecycle.Settled())
	}
	run.read(
		`{"type":"job","id":"deploy","state":"finished"}`,
		`{"type":"start","turn":"t2"}`,
		`{"type":"text","text":"Deploy finished."}`,
		`{"type":"done","turn":"t2"}`,
	)
	if !run.lifecycle.Settled() {
		t.Fatalf("Settled() = false in state %s", run.lifecycle.State())
	}
	outcome := run.lifecycle.Exited(nil)
	if outcome.Result != adapter.ResultCompleted || outcome.Turns != 2 || outcome.SessionID != "s1" ||
		outcome.Last.ID != "t2" || outcome.Last.Origin != adapter.OriginAgent {
		t.Fatalf("outcome = %+v", outcome)
	}
	wantStdin := []string{
		`{"op":"hello"}` + "\n",
		`{"model":"acme-1","op":"turn","prompt":"deploy"}` + "\n",
		`{"id":"a1","op":"answer","result":true}` + "\n",
	}
	if !slices.Equal(run.stdin, wantStdin) {
		t.Fatalf("stdin = %q, want %q", run.stdin, wantStdin)
	}
}

// TestAdapterExampleAdapterReportsTypedFailures checks a context-limit event, a
// sign-in error on stderr, and a missing session that counts only before the
// turn starts.
func TestAdapterExampleAdapterReportsTypedFailures(t *testing.T) {
	a := adapterExampleAdapter{}
	run := adapterNewPlatformRun(t, a, service.RunRequest{})
	if err := run.send(adapter.Input{Kind: adapter.InputTurn}); err != nil {
		t.Fatalf("send(turn) = %v", err)
	}
	run.read(`{"type":"error","code":"context","message":"too long"}`)
	if outcome := run.lifecycle.Exited(errors.New("exit status 1")); !errors.Is(outcome.Err, service.ErrContextLimit) {
		t.Fatalf("outcome = %+v, want ErrContextLimit", outcome)
	}
	if err := a.ClassifyFailure(adapter.Failure{ExitCode: 1, Stderr: "error: please log in"}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("ClassifyFailure(stderr) = %v, want ErrNotSignedIn", err)
	}
	missing := &adapter.Event{Kind: adapter.EventFailed, Message: "no session s0"}
	if err := a.ClassifyFailure(adapter.Failure{ExitCode: 1, Event: missing}); !errors.Is(err, service.ErrSessionNotFound) {
		t.Fatalf("ClassifyFailure(before start) = %v, want ErrSessionNotFound", err)
	}
	if err := a.ClassifyFailure(adapter.Failure{ExitCode: 1, Event: missing, Started: true}); err != nil {
		t.Fatalf("ClassifyFailure(after start) = %v, want nil", err)
	}
}

// TestAdapterExampleAdapterUsesTheMachine checks the parts that reach the CLI or its
// files outside a run: a two-way capability probe, a context export, and a
// login check.
func TestAdapterExampleAdapterUsesTheMachine(t *testing.T) {
	a := adapterExampleAdapter{}
	machine := &adapterFakeMachine{
		files: map[string]string{
			"auth.json":               "{\"mode\":\"chatgpt\"}",
			"sessions/2026/s0.jsonl":  "{\"role\":\"user\"}\n{\"role\":\"assistant\"}\n",
			"sessions/2026/old.jsonl": "{}\n",
			"archived/2025/s0.jsonl":  "{}\n",
		},
		answer: func(write string) []string {
			switch strings.TrimSpace(write) {
			case `{"op":"hello"}`:
				return []string{`{"type":"ready","session":"probe"}`}
			case `{"op":"models"}`:
				return []string{`{"type":"progress"}`, `{"type":"models","models":["acme-1","acme-2"]}`}
			default:
				return nil
			}
		},
	}
	login := adapter.Login{Machine: machine}

	caps, err := a.Capabilities(context.Background(), login)
	if err != nil || caps.Source != service.CapabilitySourceLive || len(caps.Models) != 2 || caps.Models[1].ID != "acme-2" {
		t.Fatalf("Capabilities() = %+v, %v", caps, err)
	}
	if !slices.Equal(machine.args, []string{"serve", "--stdio"}) {
		t.Fatalf("probe args = %v", machine.args)
	}
	if caps, err := a.Capabilities(context.Background(), adapter.Login{}); err == nil || caps.Source != service.CapabilitySourceFallback {
		t.Fatalf("Capabilities() without a machine = %+v, %v; want fallback and an error", caps, err)
	}

	exported, err := a.ExportContext(context.Background(), service.RunRequest{ResumeID: "s0"}, login)
	if err != nil || string(exported.Items) != `[{"role":"user"},{"role":"assistant"}]` {
		t.Fatalf("ExportContext() = %s, %v", exported.Items, err)
	}
	if _, err := a.ExportContext(context.Background(), service.RunRequest{ResumeID: "gone"}, login); !errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("ExportContext(missing) = %v, want ErrCompactionUnavailable", err)
	}

	if err := a.CheckLogin(context.Background(), login); err != nil {
		t.Fatalf("CheckLogin() = %v, want nil", err)
	}
	machine.files["auth.json"] = `{"mode":"apikey"}`
	if err := a.CheckLogin(context.Background(), login); !errors.Is(err, adapterErrAPIKeyLogin) {
		t.Fatalf("CheckLogin(api key) = %v, want adapterErrAPIKeyLogin", err)
	}
	if err := machine.Remove(context.Background(), "auth.json"); err != nil {
		t.Fatal(err)
	}
	if err := a.CheckLogin(context.Background(), login); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("CheckLogin(missing) = %v, want ErrNotSignedIn", err)
	}
}

// TestAdapterExampleAdapterTurnsOptionsIntoFlags checks the path of an option from
// the values a user chose to the CLI's flags: Resolve checks them and fills
// defaults, and Launch passes only the options that have a value.
func TestAdapterExampleAdapterTurnsOptionsIntoFlags(t *testing.T) {
	a := adapterExampleAdapter{}
	options, err := a.Manifest().Options.Resolve(adapter.OptionValues{
		adapter.StandardSystemPrompt: json.RawMessage(`"You review pull requests."`),
		adapter.StandardMaxTurns:     json.RawMessage(`12`),
		"acme.verbose":               json.RawMessage(`true`),
	})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	spec, err := a.Launch(adapter.Run{Options: options}, adapter.LaunchContext{WorkDir: "/workspace"})
	if err != nil {
		t.Fatalf("Launch() = %v", err)
	}
	want := []string{
		"serve", "--stdio", "--cwd", "/workspace",
		"--system-prompt", "You review pull requests.", "--max-turns", "12", "--verbose", "--sandbox", "workspace-write",
	}
	if !slices.Equal(spec.Args, want) {
		t.Fatalf("Args = %q, want %q", spec.Args, want)
	}

	defaults, err := a.Manifest().Options.Resolve(nil)
	if err != nil {
		t.Fatalf("Resolve(nil) = %v", err)
	}
	spec, _ = a.Launch(adapter.Run{Options: defaults}, adapter.LaunchContext{WorkDir: "/workspace"})
	if want := []string{"serve", "--stdio", "--cwd", "/workspace", "--sandbox", "workspace-write"}; !slices.Equal(spec.Args, want) {
		t.Fatalf("Args with defaults = %q, want %q", spec.Args, want)
	}

	if _, err := a.Manifest().Options.Resolve(adapter.OptionValues{adapter.StandardMaxTurns: json.RawMessage(`0`)}); !errors.Is(err, adapter.ErrInvalidOption) {
		t.Fatalf("Resolve(max turns 0) = %v, want ErrInvalidOption", err)
	}
}

// TestAdapterExampleAdapterWritesMCPServersWithoutSecrets checks that the MCP
// servers of a run reach the CLI as a temporary config file that references
// each secret by variable, and that a secret option is passed the same way.
func TestAdapterExampleAdapterWritesMCPServersWithoutSecrets(t *testing.T) {
	a := adapterExampleAdapter{}
	servers := adapterSampleMCPServers()
	if err := servers.Validate(a.Manifest().MCP.Transports); err != nil {
		t.Fatalf("MCPServers.Validate() = %v", err)
	}
	options, err := a.Manifest().Options.Resolve(adapter.OptionValues{"acme.github_token": json.RawMessage(`true`)})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	run := adapter.Run{Options: options, MCPServers: servers}
	spec, err := a.Launch(run, adapter.LaunchContext{WorkDir: "/workspace", TempDir: "/tmp/run-1"})
	if err != nil {
		t.Fatalf("Launch() = %v", err)
	}
	if err := spec.Validate(a.Manifest(), run); err != nil {
		t.Fatalf("LaunchSpec.Validate() = %v", err)
	}
	wantArgs := []string{
		"serve", "--stdio", "--cwd", "/workspace", "--sandbox", "workspace-write",
		"--github-token-env", "GITHUB_TOKEN", "--mcp-config", "/tmp/run-1/mcp.json",
	}
	if !slices.Equal(spec.Args, wantArgs) {
		t.Fatalf("Args = %q, want %q", spec.Args, wantArgs)
	}
	if len(spec.TempFiles) != 1 || spec.TempFiles[0].Name != "mcp.json" {
		t.Fatalf("TempFiles = %+v", spec.TempFiles)
	}
	want := `{"mcpServers":{"docs":{"headers":{"Authorization":"${REMOTE_MCP_DOCS_AUTH}"},"type":"http","url":"https://docs.acme.example/mcp"},` +
		`"github":{"args":["-y","@acme/github-mcp"],"command":"npx","env":{"GITHUB_TOKEN":"${REMOTE_MCP_GITHUB_TOKEN}","LOG_LEVEL":"warn"},"type":"stdio"}}}`
	if got := string(spec.TempFiles[0].Content); got != want {
		t.Fatalf("mcp.json = %s\nwant      %s", got, want)
	}
}

// TestAdapterExampleAdapterManagesExtensions checks listing, installing, disabling,
// and removing plugins through the Machine.
func TestAdapterExampleAdapterManagesExtensions(t *testing.T) {
	a := adapterExampleAdapter{}
	machine := &adapterFakeMachine{outputs: func(args []string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "plugin list --json":
			return []byte(`[{"id":"review@acme-plugins","version":"1.0.0","source":"acme-plugins","enabled":true}]`), nil
		case "plugin install lint@acme-plugins --json":
			return []byte(`{"id":"lint@acme-plugins","version":"2.1.0","source":"acme-plugins","enabled":true}`), nil
		default:
			return nil, nil
		}
	}}
	login := adapter.Login{AccountID: "work", Machine: machine}
	ctx := context.Background()

	listed, err := a.ListExtensions(ctx, login)
	if err != nil || len(listed) != 1 || listed[0] != (adapter.Extension{Kind: adapter.ExtensionPlugin, ID: "review@acme-plugins", Label: "review@acme-plugins", Version: "1.0.0", Source: "acme-plugins", Enabled: true}) {
		t.Fatalf("ListExtensions() = %+v, %v", listed, err)
	}
	installed, err := a.InstallExtension(ctx, login, adapter.ExtensionPlugin, "lint@acme-plugins")
	if err != nil || installed.ID != "lint@acme-plugins" || installed.Version != "2.1.0" {
		t.Fatalf("InstallExtension() = %+v, %v", installed, err)
	}
	if _, err := a.InstallExtension(ctx, login, adapter.ExtensionMCPServer, "github"); err == nil {
		t.Fatal("InstallExtension(mcp-server) succeeded for a CLI that manages only plugins")
	}
	if err := a.SetExtensionEnabled(ctx, login, adapter.ExtensionPlugin, "review@acme-plugins", false); err != nil {
		t.Fatalf("SetExtensionEnabled() = %v", err)
	}
	if err := a.RemoveExtension(ctx, login, adapter.ExtensionPlugin, "review@acme-plugins"); err != nil {
		t.Fatalf("RemoveExtension() = %v", err)
	}
	want := [][]string{
		{"plugin", "list", "--json"},
		{"plugin", "install", "lint@acme-plugins", "--json"},
		{"plugin", "disable", "review@acme-plugins"},
		{"plugin", "uninstall", "review@acme-plugins"},
	}
	if !slices.EqualFunc(machine.commands, want, slices.Equal[[]string]) {
		t.Fatalf("commands = %q, want %q", machine.commands, want)
	}
}

// TestAdapterExampleAdapterSendsAttachmentsAndCommands checks a message with an
// image and a command message, each checked against the manifest's Input
// section and turned into the CLI's requests.
func TestAdapterExampleAdapterSendsAttachmentsAndCommands(t *testing.T) {
	a := adapterExampleAdapter{}
	support := a.Manifest().Input
	withImage := adapter.Message{Parts: []adapter.Part{
		{Kind: adapter.PartText, Text: "What is wrong on this page?"},
		{Kind: adapter.PartImage, Name: "shot.png", MediaType: "image/png", Data: []byte("png bytes"), Path: "/tmp/run-1/shot.png"},
	}}
	compact := adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartCommand, Name: "compact"}}}
	for name, message := range map[string]adapter.Message{"image": withImage, "command": compact} {
		if err := message.Validate(support); err != nil {
			t.Fatalf("%s: Validate() = %v", name, err)
		}
	}

	run := adapterNewPlatformRun(t, a, service.RunRequest{Model: "acme-1"})
	if err := run.send(adapter.Input{Kind: adapter.InputTurn, Message: withImage}); err != nil {
		t.Fatalf("send(image) = %v", err)
	}
	run.read(`{"type":"done","turn":"t1"}`)
	if err := run.send(adapter.Input{Kind: adapter.InputTurn, Message: compact}); err != nil {
		t.Fatalf("send(compact) = %v", err)
	}
	want := []string{
		`{"op":"hello"}` + "\n",
		`{"images":["/tmp/run-1/shot.png"],"model":"acme-1","op":"turn","prompt":"What is wrong on this page?"}` + "\n",
		`{"op":"compact"}` + "\n",
	}
	if !slices.Equal(run.stdin, want) {
		t.Fatalf("stdin = %q, want %q", run.stdin, want)
	}
}

// TestAdapterExampleAdapterKeepsAccountLogins checks the example's saved
// accounts: the login it reads from and writes to its files, the account
// a login names, and what the CLI says about it.
func TestAdapterExampleAdapterKeepsAccountLogins(t *testing.T) {
	a := adapterExampleAdapter{}
	if _, err := a.ReadLogin("subscription", map[string][]byte{}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("ReadLogin(no files) = %v, want ErrNotSignedIn", err)
	}
	files, err := a.WriteLogin("subscription", map[string][]byte{}, json.RawMessage(`"ana.secret"`))
	if err != nil {
		t.Fatal(err)
	}
	login, err := a.ReadLogin("subscription", files)
	if err != nil || string(login) != `"ana.secret"` {
		t.Fatalf("ReadLogin(written) = %s, %v", login, err)
	}
	if identity := a.AccountIdentity("subscription", login); identity["account"] != "ana" {
		t.Fatalf("AccountIdentity() = %v", identity)
	}
	if _, err := a.WriteLogin("subscription", files, json.RawMessage(`{}`)); err == nil {
		t.Fatal("WriteLogin() took a login of another kind")
	}
	machine := &adapterFakeMachine{outputs: func(args []string) ([]byte, error) {
		return []byte("ana@example.com max\n"), nil
	}}
	profile, err := a.DescribeAccount(context.Background(), adapter.Login{Method: "subscription", Machine: machine})
	if err != nil || profile.Email != "ana@example.com" || profile.Plan != "max" || !slices.Equal(machine.commands[0], []string{"whoami"}) {
		t.Fatalf("DescribeAccount() = %+v, %v", profile, err)
	}
	if patterns := a.SessionFiles("s1"); !slices.Equal(patterns, []string{"sessions/*/s1.jsonl"}) {
		t.Fatalf("SessionFiles() = %v", patterns)
	}
}
