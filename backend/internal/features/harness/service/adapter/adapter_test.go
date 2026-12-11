package adapter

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

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// errAPIKeyLogin is the example CLI's refusal of an API-key login.
var errAPIKeyLogin = errors.New("acme is signed in with an API key")

// exampleAdapter is a complete adapter for an imaginary CLI that speaks a
// two-way JSON-lines protocol. It shows what an integration writes: a
// manifest, launch arguments, a protocol, failure mapping, discovery through
// a two-way probe, a context export that reads session files, and a login
// check.
type exampleAdapter struct{}

// exampleProtocol is the per-process state of exampleAdapter's protocol.
type exampleProtocol struct {
	req service.RunRequest
}

// modelProbe is the protocol of a capability probe: a handshake, then one
// models request, then the input closes.
type modelProbe struct {
	models []string
}

// exampleLine is one message the imaginary CLI prints.
type exampleLine struct {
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

// fakeMachine is a Machine with files in memory and a scripted CLI that
// answers each line written to it, and each one-shot command.
type fakeMachine struct {
	files    map[string]string
	answer   func(write string) []string
	args     []string
	outputs  func(args []string) ([]byte, error)
	commands [][]string
}

// examplePlugin is one plugin as the imaginary CLI prints it.
type examplePlugin struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Source  string `json:"source"`
	Enabled bool   `json:"enabled"`
}

// bareAdapter has only the required methods, around any manifest.
type bareAdapter struct {
	manifest Manifest
}

// Manifest returns the imaginary CLI's manifest; it cannot steer a turn. It
// loads MCP servers of both transports and manages its plugins. Its options
// are two standard controls, two of its own, and a secret.
func (exampleAdapter) Manifest() Manifest {
	manifest := deviceCodeManifest()
	manifest.Features.Turns.Steering = false
	manifest.MCP = MCPSupport{Transports: []MCPTransport{MCPStdio, MCPHTTP}}
	manifest.Input = InputSupport{
		Parts:       []PartKind{PartImage, PartFile, PartSkill, PartCommand},
		MediaTypes:  []string{"image/png", "image/jpeg", "application/pdf"},
		MaxBytes:    5 << 20,
		FilesOnDisk: true,
		Commands:    []string{"compact"},
	}
	manifest.Extensions = ExtensionSupport{Kinds: []ExtensionKind{ExtensionPlugin}}
	one := 1.0
	manifest.Options = OptionSet{
		{ID: "acme.github_token", Label: "GitHub token", Type: OptionSecret, EnvVar: "GITHUB_TOKEN"},
		{ID: StandardSystemPrompt, Label: "System prompt", Type: OptionText, SessionBound: true},
		{ID: StandardMaxTurns, Label: "Max turns", Type: OptionNumber, Min: &one},
		{ID: "acme.verbose", Label: "Verbose logs", Type: OptionBool},
		{
			ID: "acme.sandbox", Label: "Sandbox", Type: OptionChoice,
			Choices: []Choice{{Value: "read-only", Label: "Read only"}, {Value: "workspace-write", Label: "Workspace"}},
			Default: json.RawMessage(`"workspace-write"`),
		},
	}
	return manifest
}

// Launch returns the session-mode arguments, resuming the request's session,
// with a flag for each option that has a value.
func (exampleAdapter) Launch(run Run, at LaunchContext) (LaunchSpec, error) {
	args := []string{"serve", "--stdio", "--cwd", at.WorkDir}
	if run.Request.ResumeID != "" {
		args = append(args, "--resume", run.Request.ResumeID)
	}
	if prompt, ok := run.Options.String(StandardSystemPrompt); ok {
		args = append(args, "--system-prompt", prompt)
	}
	if turns, ok := run.Options.Number(StandardMaxTurns); ok {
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
	spec := LaunchSpec{Args: args}
	if len(run.MCPServers) > 0 {
		config, err := exampleMCPConfig(run.MCPServers)
		if err != nil {
			return LaunchSpec{}, err
		}
		spec.TempFiles = []TempFile{{Name: "mcp.json", Content: config}}
		spec.Args = append(spec.Args, "--mcp-config", path.Join(at.TempDir, "mcp.json"))
	}
	return spec, nil
}

// ListExtensions returns the plugins `acme plugin list --json` prints.
func (exampleAdapter) ListExtensions(ctx context.Context, login Login) ([]Extension, error) {
	output, err := login.Machine.Output(ctx, "plugin", "list", "--json")
	if err != nil {
		return nil, err
	}
	var plugins []examplePlugin
	if err := json.Unmarshal(output, &plugins); err != nil {
		return nil, err
	}
	extensions := make([]Extension, 0, len(plugins))
	for _, plugin := range plugins {
		extensions = append(extensions, plugin.extension())
	}
	return extensions, nil
}

// InstallExtension installs a plugin from source with `acme plugin install`.
func (exampleAdapter) InstallExtension(ctx context.Context, login Login, kind ExtensionKind, source string) (Extension, error) {
	if kind != ExtensionPlugin {
		return Extension{}, errors.New("acme manages only plugins")
	}
	output, err := login.Machine.Output(ctx, "plugin", "install", source, "--json")
	if err != nil {
		return Extension{}, err
	}
	var plugin examplePlugin
	if err := json.Unmarshal(output, &plugin); err != nil {
		return Extension{}, err
	}
	return plugin.extension(), nil
}

// RemoveExtension uninstalls a plugin.
func (exampleAdapter) RemoveExtension(ctx context.Context, login Login, _ ExtensionKind, id string) error {
	_, err := login.Machine.Output(ctx, "plugin", "uninstall", id)
	return err
}

// SetExtensionEnabled enables or disables a plugin.
func (exampleAdapter) SetExtensionEnabled(ctx context.Context, login Login, _ ExtensionKind, id string, enabled bool) error {
	command := "disable"
	if enabled {
		command = "enable"
	}
	_, err := login.Machine.Output(ctx, "plugin", command, id)
	return err
}

// exampleMCPConfig writes servers in the imaginary CLI's config format. A
// secret becomes a ${VARIABLE} reference, which the CLI expands from its
// environment; its value never reaches the file.
func exampleMCPConfig(servers MCPServers) ([]byte, error) {
	settings := func(list []MCPSetting) map[string]string {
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
		case MCPStdio:
			entries[server.Name] = map[string]any{"type": "stdio", "command": server.Command, "args": server.Args, "env": settings(server.Env)}
		case MCPHTTP:
			entries[server.Name] = map[string]any{"type": "http", "url": server.URL, "headers": settings(server.Headers)}
		}
	}
	return json.Marshal(map[string]any{"mcpServers": entries})
}

// extension returns p as an Extension.
func (p examplePlugin) extension() Extension {
	return Extension{Kind: ExtensionPlugin, ID: p.ID, Label: p.ID, Version: p.Version, Source: p.Source, Enabled: p.Enabled}
}

// NewProtocol returns the protocol state of one process.
func (exampleAdapter) NewProtocol(run Run) Protocol {
	return &exampleProtocol{req: run.Request}
}

// ClassifyFailure recognizes a sign-in error on stderr, and a missing
// session only when the CLI refused the input before a turn began.
func (exampleAdapter) ClassifyFailure(failure Failure) error {
	switch {
	case strings.Contains(failure.Stderr, "please log in"):
		return ErrNotSignedIn
	case !failure.Started && failure.Event != nil && strings.HasPrefix(failure.Event.Message, "no session"):
		return service.ErrSessionNotFound
	default:
		return nil
	}
}

// Capabilities asks the CLI for its models over the two-way protocol.
func (exampleAdapter) Capabilities(ctx context.Context, login Login) (service.Capabilities, error) {
	fallback := service.Capabilities{Provider: "acme", Source: service.CapabilitySourceFallback, Warning: "models unavailable"}
	if login.Machine == nil {
		return fallback, errors.New("acme: nowhere to run")
	}
	probe := &modelProbe{}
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
func (exampleAdapter) ExportContext(ctx context.Context, req service.RunRequest, login Login) (json.RawMessage, error) {
	matches, err := login.Machine.Glob(ctx, "sessions/*/"+req.ResumeID+".jsonl")
	if err != nil {
		return nil, err
	}
	if len(matches) != 1 {
		return nil, service.ErrCompactionUnavailable
	}
	content, err := login.Machine.ReadFile(ctx, matches[0], 0)
	if err != nil {
		return nil, err
	}
	items := []json.RawMessage{}
	for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
		items = append(items, json.RawMessage(line))
	}
	return json.Marshal(items)
}

// CheckLogin refuses a missing login and an API-key login.
func (exampleAdapter) CheckLogin(ctx context.Context, login Login) error {
	content, err := login.Machine.ReadFile(ctx, "auth.json", 0)
	if err != nil {
		return ErrNotSignedIn
	}
	if strings.Contains(string(content), `"mode":"apikey"`) {
		return errAPIKeyLogin
	}
	return nil
}

// Start writes the handshake.
func (p *exampleProtocol) Start() (Output, error) {
	return Output{Writes: [][]byte{[]byte(`{"op":"hello"}` + "\n")}}, nil
}

// Decode turns one CLI line into events.
func (p *exampleProtocol) Decode(line []byte) (Output, error) {
	var message exampleLine
	if err := json.Unmarshal(line, &message); err != nil {
		return Output{}, err
	}
	var event Event
	switch message.Type {
	case "ready":
		event = Event{Kind: EventSessionIdentified, SessionID: message.Session}
	case "start":
		event = Event{Kind: EventTurnStarted, TurnID: message.Turn}
	case "text":
		event = Event{Kind: EventContent, Content: &service.Event{Type: service.EventAssistantTextDelta, Text: message.Text}}
	case "job":
		event = Event{Kind: EventJobStarted, JobID: message.ID}
		if message.State == "finished" {
			event.Kind = EventJobFinished
		}
	case "ask":
		event = Event{Kind: EventInteractionRequested, Interaction: &Interaction{ID: message.ID, Method: "approval"}}
	case "done":
		event = Event{Kind: EventTurnCompleted, TurnID: message.Turn, Interrupted: message.State == "interrupted"}
	case "error":
		event = Event{Kind: EventFailed, Message: message.Message}
		if message.Code == "context" {
			event.Err = service.ErrContextLimit
		}
	default:
		return Output{}, nil
	}
	return Output{Events: []Event{event}}, nil
}

// Send turns platform input into requests: a command becomes its own
// request, and a turn carries its text and the paths of its images.
// Steering is not supported.
func (p *exampleProtocol) Send(input Input) (Output, error) {
	var request any
	switch input.Kind {
	case InputTurn:
		if parts := input.Message.Parts; len(parts) == 1 && parts[0].Kind == PartCommand {
			request = map[string]string{"op": parts[0].Name}
			break
		}
		turn := map[string]any{"op": "turn", "prompt": input.Message.Text(), "model": p.req.Model}
		var images []string
		for _, part := range input.Message.Parts {
			if part.Kind == PartImage {
				images = append(images, part.Path)
			}
		}
		if len(images) > 0 {
			turn["images"] = images
		}
		request = turn
	case InputAnswer:
		request = map[string]any{"op": "answer", "id": input.Answer.ID, "result": input.Answer.Result}
	case InputInterrupt:
		request = map[string]string{"op": "interrupt"}
	default:
		return Output{}, ErrInputUnsupported
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return Output{}, err
	}
	return Output{Writes: [][]byte{append(encoded, '\n')}}, nil
}

// Start writes the handshake.
func (p *modelProbe) Start() (Output, error) {
	return Output{Writes: [][]byte{[]byte(`{"op":"hello"}` + "\n")}}, nil
}

// Decode asks for the models once the CLI is ready, then keeps them and
// closes the input.
func (p *modelProbe) Decode(line []byte) (Output, error) {
	var message exampleLine
	if err := json.Unmarshal(line, &message); err != nil {
		return Output{}, err
	}
	switch message.Type {
	case "ready":
		return Output{Writes: [][]byte{[]byte(`{"op":"models"}` + "\n")}}, nil
	case "models":
		p.models = message.Models
		return Output{CloseInput: true}, nil
	default:
		return Output{}, nil
	}
}

// Send refuses input; a probe takes none.
func (p *modelProbe) Send(Input) (Output, error) {
	return Output{}, ErrInputUnsupported
}

// Home returns the CLI home.
func (m *fakeMachine) Home() string { return "/root/.acme" }

// WorkDir returns the folder commands start in.
func (m *fakeMachine) WorkDir() string { return "/workspace" }

// Output records the command and returns what outputs scripts for it.
func (m *fakeMachine) Output(_ context.Context, args ...string) ([]byte, error) {
	m.commands = append(m.commands, args)
	if m.outputs == nil {
		return nil, errors.New("fakeMachine.Output is not scripted")
	}
	return m.outputs(args)
}

// CombinedOutput is Output, for these tests.
func (m *fakeMachine) CombinedOutput(ctx context.Context, args ...string) ([]byte, error) {
	return m.Output(ctx, args...)
}

// Converse drives protocol against the scripted CLI until the protocol
// closes the input, and fails when the CLI has nothing more to say first.
func (m *fakeMachine) Converse(_ context.Context, protocol Protocol, args ...string) error {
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
func (m *fakeMachine) ReadFile(_ context.Context, name string, offset int64) ([]byte, error) {
	content, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(content[offset:]), nil
}

// Glob returns the sorted file names matching pattern.
func (m *fakeMachine) Glob(_ context.Context, pattern string) ([]string, error) {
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
func (m *fakeMachine) Remove(_ context.Context, name string) error {
	delete(m.files, name)
	return nil
}

// PrivateDir returns a fixed folder.
func (m *fakeMachine) PrivateDir(context.Context) (string, func(), error) {
	return "/tmp/acme-private", func() {}, nil
}

// Manifest returns the manifest.
func (a bareAdapter) Manifest() Manifest { return a.manifest }

// Launch returns no arguments.
func (bareAdapter) Launch(Run, LaunchContext) (LaunchSpec, error) {
	return LaunchSpec{}, nil
}

// NewProtocol returns the example protocol.
func (bareAdapter) NewProtocol(run Run) Protocol { return &exampleProtocol{req: run.Request} }

// ClassifyFailure recognizes nothing.
func (bareAdapter) ClassifyFailure(Failure) error { return nil }

// Capabilities returns an empty catalog.
func (bareAdapter) Capabilities(context.Context, Login) (service.Capabilities, error) {
	return service.Capabilities{}, nil
}

// quotaAdapter implements QuotaReader around any manifest.
type quotaAdapter struct{ bareAdapter }

// ReadQuota returns no windows.
func (quotaAdapter) ReadQuota(context.Context, Login) ([]service.Quota, error) { return nil, nil }

// extensionAdapter implements ExtensionManager around any manifest.
type extensionAdapter struct{ bareAdapter }

// ListExtensions returns none.
func (extensionAdapter) ListExtensions(context.Context, Login) ([]Extension, error) { return nil, nil }

// InstallExtension installs nothing.
func (extensionAdapter) InstallExtension(context.Context, Login, ExtensionKind, string) (Extension, error) {
	return Extension{}, nil
}

// RemoveExtension removes nothing.
func (extensionAdapter) RemoveExtension(context.Context, Login, ExtensionKind, string) error {
	return nil
}

// SetExtensionEnabled changes nothing.
func (extensionAdapter) SetExtensionEnabled(context.Context, Login, ExtensionKind, string, bool) error {
	return nil
}

// keyAdapter implements KeyValidator around any manifest.
type keyAdapter struct{ bareAdapter }

// ValidateKeyFormat accepts any keys.
func (keyAdapter) ValidateKeyFormat(string, map[string]string) error { return nil }

// ValidateKey accepts any keys.
func (keyAdapter) ValidateKey(context.Context, string, map[string]string) error { return nil }

// checkedKeyAdapter is a key adapter that also checks logins.
type checkedKeyAdapter struct{ keyAdapter }

// CheckLogin accepts any login.
func (checkedKeyAdapter) CheckLogin(context.Context, Login) error { return nil }

// platformRun is the part of the platform's process loop this test needs:
// it hands input and stdout lines to the protocol and the lifecycle, and
// collects what would be written to stdin.
type platformRun struct {
	t         *testing.T
	protocol  Protocol
	lifecycle *Lifecycle
	stdin     []string
}

// newPlatformRun starts a run of a for req, as the platform would after
// spawning the process.
func newPlatformRun(t *testing.T, a RemoteHarnessAdapter, req service.RunRequest) *platformRun {
	t.Helper()
	run := &platformRun{t: t, protocol: a.NewProtocol(Run{Request: req}), lifecycle: NewLifecycle(a.Manifest().Features.Turns)}
	output, err := run.protocol.Start()
	if err != nil {
		t.Fatalf("Start() = %v", err)
	}
	run.apply(output)
	return run
}

// send passes input through Allow, the protocol, and Sent.
func (r *platformRun) send(input Input) error {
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
func (r *platformRun) read(lines ...string) {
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
func (r *platformRun) apply(output Output) {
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

// TestValidateChecksFeaturesAgainstInterfaces checks that a manifest's
// claims and an adapter's optional interfaces must agree in both directions.
func TestValidateChecksFeaturesAgainstInterfaces(t *testing.T) {
	withQuota := deviceCodeManifest()
	withQuota.Features.Platform.Quota = true
	noExport := deviceCodeManifest()
	noExport.Features.Handoff = HandoffFeatures{}
	withPlugins := noExport
	withPlugins.Extensions = ExtensionSupport{Kinds: []ExtensionKind{ExtensionPlugin}}

	cases := map[string]struct {
		adapter RemoteHarnessAdapter
		want    error
	}{
		"complete example":          {exampleAdapter{}, nil},
		"nil adapter":               {nil, ErrInvalidManifest},
		"invalid manifest":          {bareAdapter{Manifest{}}, ErrInvalidManifest},
		"compaction without export": {bareAdapter{deviceCodeManifest()}, ErrFeatureMismatch},
		"quota without reader":      {bareAdapter{withQuota}, ErrFeatureMismatch},
		"reader without quota":      {quotaAdapter{bareAdapter{noExport}}, ErrFeatureMismatch},
		"quota with reader": {quotaAdapter{bareAdapter{func() Manifest {
			m := noExport
			m.Features.Platform.Quota = true
			return m
		}()}}, nil},
		"extensions without manager": {bareAdapter{withPlugins}, ErrFeatureMismatch},
		"manager without extensions": {extensionAdapter{bareAdapter{noExport}}, ErrFeatureMismatch},
		"manager with extensions":    {extensionAdapter{bareAdapter{withPlugins}}, nil},
		"key without validator":      {bareAdapter{keyManifestWithout(HandoffFeatures{})}, ErrFeatureMismatch},
		"key with validator":         {keyAdapter{bareAdapter{keyManifestWithout(HandoffFeatures{})}}, nil},
		"validator without key":      {keyAdapter{bareAdapter{noExport}}, ErrFeatureMismatch},
		"login check on api key":     {checkedKeyAdapter{keyAdapter{bareAdapter{keyManifestWithout(HandoffFeatures{})}}}, ErrFeatureMismatch},
	}
	for name, tc := range cases {
		err := Validate(tc.adapter)
		if (tc.want == nil && err != nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: Validate() = %v, want %v", name, err, tc.want)
		}
	}
}

// keyManifestWithout returns keyManifest with handoff in place of its
// handoff features.
func keyManifestWithout(handoff HandoffFeatures) Manifest {
	manifest := keyManifest()
	manifest.Features.Handoff = handoff
	return manifest
}

// TestExampleAdapterRunsSessionWithBackgroundJob drives the example through
// a user turn that needs an approval and leaves a job running, then the
// agent turn the job starts, as the platform would.
func TestExampleAdapterRunsSessionWithBackgroundJob(t *testing.T) {
	a := exampleAdapter{}
	req := service.RunRequest{Prompt: "deploy", Model: "acme-1", ResumeID: "s0"}
	spec, err := a.Launch(Run{Request: req}, LaunchContext{Scope: ScopeProject, WorkDir: "/workspace", Home: "/root/.acme"})
	if err != nil || spec.Validate(a.Manifest(), Run{Request: req}) != nil {
		t.Fatalf("Launch() = %+v, %v", spec, err)
	}
	if !slices.Contains(spec.Args, "--resume") {
		t.Fatalf("Args = %v, want --resume", spec.Args)
	}

	run := newPlatformRun(t, a, req)
	run.read(`{"type":"ready","session":"s1"}`)
	if err := run.send(Input{Kind: InputTurn, Message: TextMessage(req.Prompt)}); err != nil {
		t.Fatalf("send(turn) = %v", err)
	}
	if err := run.send(Input{Kind: InputSteer, Message: TextMessage("faster")}); !errors.Is(err, ErrInputUnsupported) {
		t.Fatalf("send(steer) = %v, want ErrInputUnsupported", err)
	}
	run.read(
		`{"type":"start","turn":"t1"}`,
		`{"type":"ask","id":"a1"}`,
	)
	if err := run.send(Input{Kind: InputAnswer, Answer: service.InteractionResponse{ID: "a1", Result: json.RawMessage(`true`)}}); err != nil {
		t.Fatalf("send(answer) = %v", err)
	}
	run.read(
		`{"type":"job","id":"deploy","state":"started"}`,
		`{"type":"text","text":"Deploy started."}`,
		`{"type":"done","turn":"t1"}`,
	)
	if run.lifecycle.State() != StateBackground || run.lifecycle.Settled() {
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
	if outcome.Result != ResultCompleted || outcome.Turns != 2 || outcome.SessionID != "s1" ||
		outcome.Last.ID != "t2" || outcome.Last.Origin != OriginAgent {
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

// TestExampleAdapterReportsTypedFailures checks a context-limit event, a
// sign-in error on stderr, and a missing session that counts only before the
// turn starts.
func TestExampleAdapterReportsTypedFailures(t *testing.T) {
	a := exampleAdapter{}
	run := newPlatformRun(t, a, service.RunRequest{})
	if err := run.send(Input{Kind: InputTurn}); err != nil {
		t.Fatalf("send(turn) = %v", err)
	}
	run.read(`{"type":"error","code":"context","message":"too long"}`)
	if outcome := run.lifecycle.Exited(errors.New("exit status 1")); !errors.Is(outcome.Err, service.ErrContextLimit) {
		t.Fatalf("outcome = %+v, want ErrContextLimit", outcome)
	}
	if err := a.ClassifyFailure(Failure{ExitCode: 1, Stderr: "error: please log in"}); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("ClassifyFailure(stderr) = %v, want ErrNotSignedIn", err)
	}
	missing := &Event{Kind: EventFailed, Message: "no session s0"}
	if err := a.ClassifyFailure(Failure{ExitCode: 1, Event: missing}); !errors.Is(err, service.ErrSessionNotFound) {
		t.Fatalf("ClassifyFailure(before start) = %v, want ErrSessionNotFound", err)
	}
	if err := a.ClassifyFailure(Failure{ExitCode: 1, Event: missing, Started: true}); err != nil {
		t.Fatalf("ClassifyFailure(after start) = %v, want nil", err)
	}
}

// TestExampleAdapterUsesTheMachine checks the parts that reach the CLI or its
// files outside a run: a two-way capability probe, a context export, and a
// login check.
func TestExampleAdapterUsesTheMachine(t *testing.T) {
	a := exampleAdapter{}
	machine := &fakeMachine{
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
	login := Login{Machine: machine}

	caps, err := a.Capabilities(context.Background(), login)
	if err != nil || caps.Source != service.CapabilitySourceLive || len(caps.Models) != 2 || caps.Models[1].ID != "acme-2" {
		t.Fatalf("Capabilities() = %+v, %v", caps, err)
	}
	if !slices.Equal(machine.args, []string{"serve", "--stdio"}) {
		t.Fatalf("probe args = %v", machine.args)
	}
	if caps, err := a.Capabilities(context.Background(), Login{}); err == nil || caps.Source != service.CapabilitySourceFallback {
		t.Fatalf("Capabilities() without a machine = %+v, %v; want fallback and an error", caps, err)
	}

	items, err := a.ExportContext(context.Background(), service.RunRequest{ResumeID: "s0"}, login)
	if err != nil || string(items) != `[{"role":"user"},{"role":"assistant"}]` {
		t.Fatalf("ExportContext() = %s, %v", items, err)
	}
	if _, err := a.ExportContext(context.Background(), service.RunRequest{ResumeID: "gone"}, login); !errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("ExportContext(missing) = %v, want ErrCompactionUnavailable", err)
	}

	if err := a.CheckLogin(context.Background(), login); err != nil {
		t.Fatalf("CheckLogin() = %v, want nil", err)
	}
	machine.files["auth.json"] = `{"mode":"apikey"}`
	if err := a.CheckLogin(context.Background(), login); !errors.Is(err, errAPIKeyLogin) {
		t.Fatalf("CheckLogin(api key) = %v, want errAPIKeyLogin", err)
	}
	if err := machine.Remove(context.Background(), "auth.json"); err != nil {
		t.Fatal(err)
	}
	if err := a.CheckLogin(context.Background(), login); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("CheckLogin(missing) = %v, want ErrNotSignedIn", err)
	}
}

// TestExampleAdapterTurnsOptionsIntoFlags checks the path of an option from
// the values a user chose to the CLI's flags: Resolve checks them and fills
// defaults, and Launch passes only the options that have a value.
func TestExampleAdapterTurnsOptionsIntoFlags(t *testing.T) {
	a := exampleAdapter{}
	options, err := a.Manifest().Options.Resolve(OptionValues{
		StandardSystemPrompt: json.RawMessage(`"You review pull requests."`),
		StandardMaxTurns:     json.RawMessage(`12`),
		"acme.verbose":       json.RawMessage(`true`),
	})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	spec, err := a.Launch(Run{Options: options}, LaunchContext{WorkDir: "/workspace"})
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
	spec, _ = a.Launch(Run{Options: defaults}, LaunchContext{WorkDir: "/workspace"})
	if want := []string{"serve", "--stdio", "--cwd", "/workspace", "--sandbox", "workspace-write"}; !slices.Equal(spec.Args, want) {
		t.Fatalf("Args with defaults = %q, want %q", spec.Args, want)
	}

	if _, err := a.Manifest().Options.Resolve(OptionValues{StandardMaxTurns: json.RawMessage(`0`)}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("Resolve(max turns 0) = %v, want ErrInvalidOption", err)
	}
}

// TestExampleAdapterWritesMCPServersWithoutSecrets checks that the MCP
// servers of a run reach the CLI as a temporary config file that references
// each secret by variable, and that a secret option is passed the same way.
func TestExampleAdapterWritesMCPServersWithoutSecrets(t *testing.T) {
	a := exampleAdapter{}
	servers := sampleMCPServers()
	if err := servers.Validate(a.Manifest().MCP.Transports); err != nil {
		t.Fatalf("MCPServers.Validate() = %v", err)
	}
	options, err := a.Manifest().Options.Resolve(OptionValues{"acme.github_token": json.RawMessage(`true`)})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	run := Run{Options: options, MCPServers: servers}
	spec, err := a.Launch(run, LaunchContext{WorkDir: "/workspace", TempDir: "/tmp/run-1"})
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

// TestExampleAdapterManagesExtensions checks listing, installing, disabling,
// and removing plugins through the Machine.
func TestExampleAdapterManagesExtensions(t *testing.T) {
	a := exampleAdapter{}
	machine := &fakeMachine{outputs: func(args []string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "plugin list --json":
			return []byte(`[{"id":"review@acme-plugins","version":"1.0.0","source":"acme-plugins","enabled":true}]`), nil
		case "plugin install lint@acme-plugins --json":
			return []byte(`{"id":"lint@acme-plugins","version":"2.1.0","source":"acme-plugins","enabled":true}`), nil
		default:
			return nil, nil
		}
	}}
	login := Login{AccountID: "work", Machine: machine}
	ctx := context.Background()

	listed, err := a.ListExtensions(ctx, login)
	if err != nil || len(listed) != 1 || listed[0] != (Extension{Kind: ExtensionPlugin, ID: "review@acme-plugins", Label: "review@acme-plugins", Version: "1.0.0", Source: "acme-plugins", Enabled: true}) {
		t.Fatalf("ListExtensions() = %+v, %v", listed, err)
	}
	installed, err := a.InstallExtension(ctx, login, ExtensionPlugin, "lint@acme-plugins")
	if err != nil || installed.ID != "lint@acme-plugins" || installed.Version != "2.1.0" {
		t.Fatalf("InstallExtension() = %+v, %v", installed, err)
	}
	if _, err := a.InstallExtension(ctx, login, ExtensionMCPServer, "github"); err == nil {
		t.Fatal("InstallExtension(mcp-server) succeeded for a CLI that manages only plugins")
	}
	if err := a.SetExtensionEnabled(ctx, login, ExtensionPlugin, "review@acme-plugins", false); err != nil {
		t.Fatalf("SetExtensionEnabled() = %v", err)
	}
	if err := a.RemoveExtension(ctx, login, ExtensionPlugin, "review@acme-plugins"); err != nil {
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

// TestExampleAdapterSendsAttachmentsAndCommands checks a message with an
// image and a command message, each checked against the manifest's Input
// section and turned into the CLI's requests.
func TestExampleAdapterSendsAttachmentsAndCommands(t *testing.T) {
	a := exampleAdapter{}
	support := a.Manifest().Input
	withImage := Message{Parts: []Part{
		{Kind: PartText, Text: "What is wrong on this page?"},
		{Kind: PartImage, Name: "shot.png", MediaType: "image/png", Data: []byte("png bytes"), Path: "/tmp/run-1/shot.png"},
	}}
	compact := Message{Parts: []Part{{Kind: PartCommand, Name: "compact"}}}
	for name, message := range map[string]Message{"image": withImage, "command": compact} {
		if err := message.Validate(support); err != nil {
			t.Fatalf("%s: Validate() = %v", name, err)
		}
	}

	run := newPlatformRun(t, a, service.RunRequest{Model: "acme-1"})
	if err := run.send(Input{Kind: InputTurn, Message: withImage}); err != nil {
		t.Fatalf("send(image) = %v", err)
	}
	run.read(`{"type":"done","turn":"t1"}`)
	if err := run.send(Input{Kind: InputTurn, Message: compact}); err != nil {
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
