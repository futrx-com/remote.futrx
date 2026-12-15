package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	"github.com/futrx-com/remote.futrx.com/pkg/harnesstest"
)

type switchingProvider struct {
	probeIncoming           func(context.Context, harnessservice.RunRequest, func(harnessservice.Event)) error
	contextTokens           int64
	noTokenizer             bool
	noExport                bool
	rejectMarkers           []string
	rejectedPrompts         []string
	children                int
	id                      harnessservice.ProviderID
	requests                []harnessservice.RunRequest
	exports                 []harnessservice.RunRequest
	rejectDirect            bool
	sideEffectsBeforeReject bool
	summaryErr              error
	directText              string
	directRows              json.RawMessage
	summaryText             string
	histories               []harness.History
	fail                    bool
	interrupt               bool
	missing                 bool
	noAcceptance            bool
	nextSession             int
	nativeCheckpoints       bool
	unavailableCheckpoint   bool
	errorAfterInput         error
	reuseForkSession        bool
}

func (p *switchingProvider) ID() harnessservice.ProviderID { return p.id }
func (p *switchingProvider) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{}, nil
}
func (p *switchingProvider) HistoryInput(h harness.History, input string) (string, string, error) {
	p.histories = append(p.histories, h)
	if p.id == harnessservice.ProviderCodex || p.id == harnessservice.ProviderID("minimax") {
		return codexHistoryInput(h, input)
	}
	return harnessservice.PromptWithHistory(h, input)
}

type fixtureTokenCounter struct{}

func (fixtureTokenCounter) Count(text string) (int, error) { return utf8.RuneCountInString(text), nil }

func (p *switchingProvider) CompactionConfig() harnesscompaction.Config {
	cfg := harnesscompaction.Config{NativeHistoryImport: p.id == harnessservice.ProviderCodex, IsContextLimit: harnesscompaction.NativeLimit, NewCompactor: func(source harnessservice.RunRequest) harnesscompaction.Compactor {
		p.children++
		return harnesscompaction.NativeSession(p.Run)(source)
	}}
	if p.noExport {
		cfg.NewCompactor = nil
	}
	cfg.ProbeIncoming = p.probeIncoming
	if !p.noTokenizer {
		cfg.Tokenizer = func(string) harnesscompaction.TokenCounter { return fixtureTokenCounter{} }
	}
	return cfg
}
func (p *switchingProvider) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	if req.ExportsContext() {
		p.exports = append(p.exports, req)
		if p.summaryErr != nil && (!p.rejectDirect || req.ContextOperation == harnessservice.CompactContext) {
			return p.summaryErr
		}
		text := p.summaryText
		if text == "" {
			text = string(p.id) + " native history"
		}
		if req.ContextOperation == harnessservice.ReadContext {
			if p.directText != "" {
				text = p.directText
			} else if p.rejectDirect {
				text = "direct export"
			}
		}
		items, _ := json.Marshal([]map[string]string{{"role": "developer", "content": "project instructions"}, {"role": "user", "content": "retained user input"}, {"role": "user", "content": text}})
		if req.ContextOperation == harnessservice.ReadContext && p.directRows != nil {
			items = p.directRows
		}
		emit(harnessservice.Event{Type: harnessservice.EventNativeContext, Data: items})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
		return nil
	}
	reject := p.rejectDirect && strings.Contains(req.Prompt, "direct export")
	for _, marker := range p.rejectMarkers {
		reject = reject || strings.Contains(req.HistoryPrefix+req.Prompt, marker)
	}
	if reject {
		p.rejectedPrompts = append(p.rejectedPrompts, req.HistoryPrefix+req.Prompt)
		if p.sideEffectsBeforeReject {
			emit(harnessservice.Event{Type: harnessservice.EventToolStarted, ToolName: "used"})
		}
		emit(harnessservice.Event{Type: harnessservice.EventRunFailed, Message: "prompt is too long: 1080 > 1000 tokens"})
		return harnessservice.ErrRunFailed
	}
	p.requests = append(p.requests, req)
	if p.missing && req.ResumeID != "" {
		p.missing = false
		return harnessservice.ErrSessionNotFound
	}
	if p.unavailableCheckpoint && req.NativeCheckpoint != "" {
		p.unavailableCheckpoint = false
		return harnessservice.ErrNativeCheckpointUnavailable
	}
	native := req.ResumeID
	if native == "" || (req.Fork && !p.reuseForkSession) {
		p.nextSession++
		native = fmt.Sprintf("%s-native-%d", p.id, p.nextSession)
	}
	emit(harnessservice.Event{Type: harnessservice.EventSessionUpdated, SessionID: native})
	if !p.noAcceptance {
		emit(harnessservice.Event{Type: harnessservice.EventInputAccepted, SessionID: native, Status: "test_native_ack"})
	}
	if p.errorAfterInput != nil {
		return p.errorAfterInput
	}
	emit(harnessservice.Event{
		Type: harnessservice.EventToolStarted, ItemID: "call-1", ToolName: "shell", Input: []byte(`{"command":"tests"}`),
		Raw: []byte(`{"item":{"id":"call-1","type":"commandExecution","status":"inProgress"}}`),
	})
	emit(harnessservice.Event{
		Type: harnessservice.EventToolCompleted, ItemID: "call-1", Output: string(p.id) + " tests passed",
		Raw: []byte(`{"item":{"id":"call-1","type":"commandExecution","status":"completed","aggregatedOutput":"tests passed","exitCode":0}}`),
	})
	emit(harnessservice.Event{Type: harnessservice.EventAssistantTextDelta, Text: string(p.id) + " reply"})
	if p.interrupt {
		emit(harnessservice.Event{Type: harnessservice.EventRunInterrupted})
		return nil
	}
	if p.fail {
		return errors.New("transport failed after output")
	}
	completion := harnessservice.Event{Type: harnessservice.EventRunCompleted, ContextTokens: p.contextTokens}
	if p.nativeCheckpoints {
		completion.NativeCheckpoint = fmt.Sprintf("%s-turn-%d", p.id, len(p.requests))
	}
	emit(completion)
	return nil
}

// handoffFixture runs prompts through the run service on a real SQLite chat
// store. Each run builds the service from the fixture's current settings, so
// a test changes a setting by assigning it before the next run.
type handoffFixture struct {
	store         *storage.Store
	hub           *runservice.Hub
	harnesses     *harnessservice.Registry
	compaction    *runservice.Compaction
	policy        runservice.HarnessPolicy
	audit         coreaudit.Recorder
	accountAccess runservice.AccountAccess
	projects      runservice.ProjectResolver
	options       []runservice.Option
	claude, codex *switchingProvider
	id            chat.ID
	timestamp     int64
}

// clockedStore is the store the hub writes through. It stamps every event
// with the fixture's next timestamp, so a rewind to a timestamp is exact.
type clockedStore struct {
	*storage.Store
	now *int64
}

func (s clockedStore) AppendEvent(ctx context.Context, id chat.ID, ev chat.Event) (chat.Event, error) {
	*s.now++
	ev.T = *s.now
	return s.Store.AppendEvent(ctx, id, ev)
}

func (s clockedStore) AppendStreamEvents(ctx context.Context, id chat.ID, events []chat.Event) error {
	for i := range events {
		*s.now++
		events[i].T = *s.now
	}
	return s.Store.AppendStreamEvents(ctx, id, events)
}

type testHarnessPolicy map[string]harnessmodule.Descriptor

func (p testHarnessPolicy) Descriptor(provider string) (harnessmodule.Descriptor, bool) {
	descriptor, ok := p[provider]
	return descriptor, ok
}

func (p testHarnessPolicy) SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool {
	descriptor, ok := p[provider]
	if !ok {
		return false
	}
	if len(descriptor.ExecutionScopes) == 0 {
		return true
	}
	return slices.Contains(descriptor.ExecutionScopes, scope)
}

func newHandoffFixture(t *testing.T) *handoffFixture {
	t.Helper()
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	meta, err := store.Create(context.Background(), chat.Meta{ID: "abcdef123456", Provider: harnessservice.ProviderClaude, Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	claude, codex := &switchingProvider{id: harnessservice.ProviderClaude}, &switchingProvider{id: harnessservice.ProviderCodex}
	registry := harnessservice.NewRegistry()
	if err = registry.Register(claude); err != nil {
		t.Fatal(err)
	}
	if err = registry.Register(codex); err != nil {
		t.Fatal(err)
	}
	f := &handoffFixture{store: store, harnesses: registry, claude: claude, codex: codex, id: meta.ID}
	f.hub = runservice.NewHub(clockedStore{Store: store, now: &f.timestamp})
	f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: registry, Windows: handoffWindow(4 << 20), Progress: f.hub})
	return f
}

// svc builds the run service from the fixture's current settings.
func (f *handoffFixture) svc() *runservice.Service {
	options := []runservice.Option{runservice.WithCompaction(f.compaction)}
	if f.policy != nil {
		options = append(options, runservice.WithHarnessPolicy(f.policy))
	}
	if f.audit != nil {
		options = append(options, runservice.WithAudit(f.audit))
	}
	if f.accountAccess != nil {
		options = append(options, runservice.WithAccountAccess(f.accountAccess))
	}
	return runservice.New(f.store, f.projects, f.hub, f.harnesses, append(options, f.options...)...)
}

// run sends prompt as the chat's provider and account and waits until the
// chat is idle again.
func (f *handoffFixture) run(t *testing.T, provider harnessservice.ProviderID, account, prompt string) error {
	t.Helper()
	_, err := f.store.Update(context.Background(), f.id, func(m *chat.Meta) { m.Provider = provider; m.AccountID = account })
	if err != nil {
		t.Fatal(err)
	}
	handle, err := f.svc().Start(runservice.StartInput{ChatID: f.id, Prompt: prompt}, nil)
	if err != nil {
		return err
	}
	result := <-handle.Done
	for range handle.Done {
	}
	return result.Err
}

func TestNativeHandoffPublishesTransientCompactionStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"success", nil}, {"failure", errors.New("compaction failed")}, {"interruption", context.Canceled}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHandoffFixture(t)
			if err := f.run(t, harnessservice.ProviderCodex, "", "first"); err != nil {
				t.Fatal(err)
			}
			sub, err := f.hub.Subscribe(context.Background(), f.id)
			if err != nil {
				t.Fatal(err)
			}
			defer sub.Close()
			f.codex.summaryErr = tc.err
			f.codex.rejectDirect = true
			f.claude.rejectDirect = true
			if err := f.run(t, harnessservice.ProviderClaude, "", "next"); (err != nil) != (tc.err != nil) {
				t.Fatalf("unexpected run result: %v", err)
			}
			sub.Close()
			var snapshots []chat.Event
			for ev := range sub.Events() {
				if ev.Type == "sync" {
					snapshots = append(snapshots, ev)
				}
			}
			// Initial sync, run start, compaction start and end, then run end.
			if len(snapshots) != 5 {
				t.Fatalf("got %d snapshots", len(snapshots))
			}
			active, cleared := snapshots[2], snapshots[3]
			if !active.Running || active.Handoff == nil || active.Handoff.From != harnessservice.ProviderCodex || active.Handoff.To != harnessservice.ProviderClaude {
				t.Fatalf("missing active handoff: %+v", active)
			}
			if !cleared.Running || cleared.Handoff != nil || snapshots[4].Running {
				t.Fatal("compaction status outlived the native operation")
			}
			events, err := f.store.ReadEvents(context.Background(), f.id)
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range events {
				if ev.Handoff != nil {
					t.Fatal("persisted live handoff status")
				}
			}
		})
	}
}

func TestHandoffExportsWithoutCompactingAndResumesReturningReceiver(t *testing.T) {
	f := newHandoffFixture(t)
	for _, step := range []struct {
		provider harnessservice.ProviderID
		prompt   string
	}{{harnessservice.ProviderClaude, "first request"}, {harnessservice.ProviderCodex, "second request"}, {harnessservice.ProviderClaude, "third request"}} {
		if err := f.run(t, step.provider, "", step.prompt); err != nil {
			t.Fatal(err)
		}
	}
	first, back := f.claude.requests[0], f.claude.requests[1]
	if first.ResumeID != "" || back.ResumeID != "claude-native-1" {
		t.Fatalf("resume: %q -> %q", first.ResumeID, back.ResumeID)
	}
	if strings.Contains(back.Prompt, "first request") || strings.Contains(back.Prompt, "claude reply") {
		t.Fatalf("already-covered history was replayed: %s", back.Prompt)
	}
	for _, pair := range []struct{ giver, receiver *switchingProvider }{{f.claude, f.codex}, {f.codex, f.claude}} {
		if len(pair.giver.exports) != 1 {
			t.Fatal("native compactions", pair.giver.exports)
		}
		src := pair.giver.exports[0]
		if src.ContextOperation != harnessservice.ReadContext || src.Prompt != "" || !src.Fork || src.ResumeID != string(pair.giver.id)+"-native-1" || src.NativeConversationID != string(f.id) {
			t.Fatalf("unexpected native request: %+v", src)
		}
		delivered := pair.receiver.requests[len(pair.receiver.requests)-1].Prompt
		if !strings.Contains(delivered, string(pair.giver.id)+" native history") || strings.Contains(delivered, "tests passed") {
			t.Fatal(delivered)
		}
		before, rest, found := strings.Cut(delivered, "BEGIN_REMOTE_HISTORY\n")
		raw, _, ended := strings.Cut(rest, "\nEND_REMOTE_HISTORY")
		var transfer harness.History
		if !found || !ended || before == "" || json.Unmarshal([]byte(raw), &transfer) != nil || len(transfer.Records) != 1 || transfer.Records[0].Kind != "handoff_context" {
			t.Fatal("missing native context envelope")
		}
		var entries []struct{ Role, Content string }
		if json.Unmarshal(transfer.Records[0].Data, &entries) != nil || len(entries) != 3 || entries[0].Role != "developer" || entries[0].Content != "project instructions" || entries[1].Content != "retained user input" || entries[2].Content != string(pair.giver.id)+" native history" {
			t.Fatal(delivered)
		}
	}
	if strings.Count(back.Prompt, "third request") != 1 {
		t.Fatal(back.Prompt)
	}
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	var users int
	for _, ev := range events {
		if ev.Type == "user" {
			users++
			if strings.Contains(ev.Text, "REMOTE_HISTORY") {
				t.Fatal("handoff became UI user message")
			}
		}
	}
	if users != 3 {
		t.Fatalf("user count=%d", users)
	}
	var raw []byte
	if err = f.store.DB().QueryRow(`SELECT sessions_json FROM chats WHERE id=?`, f.id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var sessions map[string]struct {
		State             string `json:"state"`
		HistoryThroughSeq int64  `json:"historyThroughSeq"`
	}
	if err = json.Unmarshal(raw, &sessions); err != nil {
		t.Fatal(err)
	}
	session := sessions[`["claude",""]`]
	if session.State != "ready" || session.HistoryThroughSeq != events[len(events)-1].Seq {
		t.Fatalf("session=%+v, tail=%d", session, events[len(events)-1].Seq)
	}
}

func TestHandoffUncertainRunsNeverResumeSameNativeSession(t *testing.T) {
	for _, failure := range []string{"transport", "interruption", "no-acceptance"} {
		t.Run(failure, func(t *testing.T) {
			f := newHandoffFixture(t)
			f.claude.fail = failure == "transport"
			f.claude.interrupt = failure == "interruption"
			f.claude.noAcceptance = failure == "no-acceptance"
			_ = f.run(t, harnessservice.ProviderClaude, "", "first request")
			f.claude.fail = false
			f.claude.interrupt = false
			f.claude.noAcceptance = false
			if err := f.run(t, harnessservice.ProviderClaude, "", "try again"); err != nil {
				t.Fatal(err)
			}
			req := f.claude.requests[1]
			if req.ResumeID != "" {
				t.Fatalf("unsafe resume=%q", req.ResumeID)
			}
			if !strings.Contains(req.Prompt, "first request") || !strings.Contains(req.Prompt, "claude reply") {
				t.Fatal("fresh session did not receive retained history")
			}
		})
	}
}

func TestHandoffMissingNativeSessionRetriesWithFullHistory(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harnessservice.ProviderClaude, "", "old question"); err != nil {
		t.Fatal(err)
	}
	f.claude.missing = true
	if err := f.run(t, harnessservice.ProviderClaude, "", "new question"); err != nil {
		t.Fatal(err)
	}
	if len(f.claude.requests) != 3 {
		t.Fatal(len(f.claude.requests))
	}
	retry := f.claude.requests[2]
	if retry.ResumeID != "" || !strings.Contains(retry.Prompt, "old question") {
		t.Fatal(retry)
	}
	if strings.Count(retry.Prompt, "new question") != 1 {
		t.Fatal("current question replayed as history")
	}
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	users := 0
	for _, ev := range events {
		if ev.Type == "user" {
			users++
		}
	}
	if users != 2 {
		t.Fatal(users)
	}
}

func TestHandoffAccountsHaveIndependentNativeSessions(t *testing.T) {
	f := newHandoffFixture(t)
	for _, step := range []struct{ account, prompt string }{{"account-a", "first"}, {"account-b", "second"}, {"account-a", "third"}} {
		if err := f.run(t, harnessservice.ProviderClaude, step.account, step.prompt); err != nil {
			t.Fatal(err)
		}
	}
	if f.claude.requests[1].ResumeID != "" {
		t.Fatal("second account resumed first account")
	}
	if f.claude.requests[2].ResumeID != "claude-native-1" {
		t.Fatal("original account mapping lost")
	}
	if !strings.Contains(f.claude.requests[2].Prompt, "claude native history") || len(f.claude.exports) != 2 || f.claude.exports[1].AccountID != "account-b" {
		t.Fatal("other account conversation missing")
	}
}

func TestHandoffAfterRewindUsesRetainedBranchOnly(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harnessservice.ProviderClaude, "", "retained question"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harnessservice.ProviderClaude, "", "discarded question"); err != nil {
		t.Fatal(err)
	}
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	var cutoff int64
	for _, event := range events {
		if event.Type == "user" && event.Text == "discarded question" {
			cutoff = event.T
		}
	}
	if cutoff == 0 {
		t.Fatal("missing rewind boundary")
	}
	if err = f.store.RewindBranch(context.Background(), f.id, cutoff); err != nil {
		t.Fatal(err)
	}
	if err = f.run(t, harnessservice.ProviderClaude, "", "replacement question"); err != nil {
		t.Fatal(err)
	}
	req := f.claude.requests[2]
	if req.ResumeID != "" {
		t.Fatal("rewind resumed native future")
	}
	if !strings.Contains(req.Prompt, "retained question") || strings.Contains(req.Prompt, "discarded question") {
		t.Fatal(req.Prompt)
	}
}

func TestFailedNativeHandoffPreservesReceiverAndRetriesOriginalGiver(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harnessservice.ProviderCodex, "", "receiver prefix"); err != nil {
		t.Fatal(err)
	}
	f.claude.nativeCheckpoints = true
	if err := f.run(t, harnessservice.ProviderClaude, "source", "giver turn"); err != nil {
		t.Fatal(err)
	}
	f.claude.summaryErr = errors.New("native checkpoint identity mismatch")
	if err := f.run(t, harnessservice.ProviderCodex, "", "failed delivery"); err == nil {
		t.Fatal("invalid native checkpoint did not stop delivery")
	}
	if len(f.codex.requests) != 1 || len(f.claude.exports) != 1 {
		t.Fatal("receiver contacted or giver retried after failed native export")
	}
	f.claude.summaryErr = nil
	if err := f.run(t, harnessservice.ProviderCodex, "", "retry"); err != nil {
		t.Fatal(err)
	}
	receiver := f.codex.requests[1]
	source := f.claude.exports[1]
	if receiver.ResumeID != "codex-native-1" || source.NativeCheckpoint != "claude-turn-1" || source.AccountID != "source" || source.Prompt != "" {
		t.Fatalf("receiver=%q source=%+v", receiver.ResumeID, source)
	}
}

func TestMissingReceiverReusesOneDirectNativeExport(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harnessservice.ProviderCodex, "", "old recipient state"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harnessservice.ProviderClaude, "", "giver"); err != nil {
		t.Fatal(err)
	}
	f.codex.missing = true
	f.claude.summaryText = strings.Repeat("native handoff 🙂 ", 15000)
	if err := f.run(t, harnessservice.ProviderCodex, "", "current request"); err != nil {
		t.Fatal(err)
	}
	if len(f.claude.exports) != 1 || len(f.codex.requests) != 3 {
		t.Fatalf("compactions=%d receiver attempts=%d", len(f.claude.exports), len(f.codex.requests))
	}
	for _, req := range f.codex.requests[1:] {
		if !strings.Contains(req.Prompt, f.claude.summaryText) || strings.Count(req.Prompt, "current request") != 1 {
			t.Fatal("receiver lost native context or duplicated current request")
		}
	}
}

func TestInterruptedGiverExportsCheckpointAndRetainedTail(t *testing.T) {
	for _, tc := range []struct {
		id           harnessservice.ProviderID
		acceptedOnly bool
	}{{harnessservice.ProviderClaude, false}, {harnessservice.ProviderCodex, true}, {harnessservice.ProviderID("minimax"), false}, {harnessservice.ProviderKimi, true}, {harnessservice.ProviderAntigravity, false}} {
		t.Run(string(tc.id), func(t *testing.T) {
			f := newHandoffFixture(t)
			giver, receiver := f.claude, f.codex
			if tc.id == harnessservice.ProviderCodex {
				giver, receiver = receiver, giver
			} else if tc.id != harnessservice.ProviderClaude {
				giver = &switchingProvider{id: tc.id}
				if err := f.harnesses.Register(giver); err != nil {
					t.Fatal(err)
				}
			}
			giver.nativeCheckpoints = tc.id != harnessservice.ProviderKimi && tc.id != harnessservice.ProviderAntigravity
			if err := f.run(t, giver.id, "giver", "finished first turn"); err != nil {
				t.Fatal(err)
			}
			// This message was saved for the UI but never accepted.
			giver.noAcceptance, giver.errorAfterInput = true, errors.New("disconnected")
			if err := f.run(t, giver.id, "giver", "unsent draft"); err == nil {
				t.Fatal("expected interruption")
			}
			giver.noAcceptance = false
			if !tc.acceptedOnly {
				giver.errorAfterInput, giver.fail = nil, true
			}
			if err := f.run(t, giver.id, "giver", "use updated brief"); err == nil {
				t.Fatal("expected interruption")
			}
			if err := f.run(t, receiver.id, "receiver", "resume here"); err != nil {
				t.Fatal(err)
			}
			if len(receiver.requests) != 1 {
				t.Fatal("unexpected receiver invocations")
			}
			input := receiver.requests[0].Prompt
			prefix := "finished first turn"
			if giver.nativeCheckpoints {
				prefix = string(giver.id) + " native history"
				if len(giver.exports) != 1 || giver.exports[0].NativeCheckpoint != string(giver.id)+"-turn-1" {
					t.Fatal("did not read the last completed checkpoint")
				}
			} else if len(giver.exports) != 0 {
				t.Fatal("used an uncertain live session")
			}
			if !strings.Contains(input, prefix) || strings.Index(input, prefix) > strings.Index(input, "use updated brief") || strings.Count(input, "use updated brief") != 1 || strings.Count(input, "resume here") != 1 || strings.Contains(input, "unsent draft") {
				t.Fatalf("incorrect retained history: %s", input)
			}
			if !tc.acceptedOnly && !strings.Contains(input, "tests passed") {
				t.Fatal("missing interrupted tool result")
			}
		})
	}
}

func TestCodexWireLimitStagesTheWholeHandoffAndElidesItOnReturn(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harnessservice.ProviderClaude, "giver", "first"); err != nil {
		t.Fatal(err)
	}
	f.claude.directText = strings.Repeat("a", (1<<20)+1)
	if err := f.run(t, harnessservice.ProviderCodex, "receiver", "continue"); err != nil {
		t.Fatal(err)
	}
	if len(f.claude.exports) != 1 || f.claude.exports[0].ContextOperation != harnessservice.ReadContext || len(f.codex.requests) != 1 {
		t.Fatal("expected one direct source read and one receiver turn")
	}
	got := f.codex.requests[0]
	if got.Prompt != "continue" || !strings.Contains(got.HistoryPrefix, f.claude.directText) || strings.Contains(got.HistoryPrefix, "continue") {
		t.Fatal("staged history lost content or duplicated the current question")
	}
	staged := harnessservice.StagedHistoryPreamble + got.HistoryPrefix
	f.codex.directRows, _ = json.Marshal([]any{
		map[string]any{"type": "message", "role": "user", "content": []map[string]string{
			{"type": "input_text", "text": staged[:1<<20]}, {"type": "input_text", "text": staged[1<<20:]},
		}},
		map[string]string{"role": "user", "content": got.Prompt},
		map[string]string{"role": "assistant", "content": "new result from Codex"},
	})
	if err := f.run(t, f.claude.id, "giver", "back to Claude"); err != nil {
		t.Fatal(err)
	}
	back := f.claude.requests[1]
	if back.ResumeID != "claude-native-1" || strings.Contains(back.Prompt, f.claude.directText) ||
		strings.Count(back.Prompt, "continue") != 1 || strings.Count(back.Prompt, "new result from Codex") != 1 || strings.Count(back.Prompt, "back to Claude") != 1 {
		t.Fatal("returning receiver repeated staged history or lost the new turn")
	}

}

func (f *handoffFixture) rewindAfterToolResult(t *testing.T, provider harnessservice.ProviderID, account, output string) {
	t.Helper()
	ctx := context.Background()
	for _, event := range []chat.Event{
		{Type: "user", Text: "oldest recovery message"},
		{Type: "tool_use_start", ID: "pair", Name: "read_file"},
		{Type: "tool_use_end", ID: "pair", Output: output},
		{Type: "assistant_text", Text: "newest retained message"},
		{Type: "user", Text: "discarded question"},
	} {
		f.timestamp++
		event.T, event.TurnID, event.Provider, event.AccountID = f.timestamp, "partial-turn", provider, account
		if _, err := f.store.AppendEvent(ctx, f.id, event); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.RewindBranch(ctx, f.id, f.timestamp); err != nil {
		t.Fatal(err)
	}
}

func TestRewoundCodexStagesOversizedHistoryAfterCheckpoint(t *testing.T) {
	for _, reject := range []bool{false, true} {
		t.Run(fmt.Sprintf("receiver_rejects_staged_history=%t", reject), func(t *testing.T) {
			f := newHandoffFixture(t)
			f.policy = testHarnessPolicy{"codex": harnessDescriptor(t, harnessservice.ProviderCodex)}
			f.codex.nativeCheckpoints = true
			if err := f.run(t, f.codex.id, "owner", "already checkpointed"); err != nil {
				t.Fatal(err)
			}
			output := strings.Repeat("x", 1<<20)
			f.rewindAfterToolResult(t, f.codex.id, "owner", output)
			if reject {
				f.codex.rejectMarkers = []string{output}
			}
			var probes int
			f.codex.probeIncoming = func(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
				probes++
				if !reject || !req.Fork || req.NativeCheckpoint != "codex-turn-1" || req.ResumeID != "codex-native-1" || req.Prompt != "" ||
					strings.Contains(req.HistoryPrefix, "resume") || strings.Contains(req.HistoryPrefix, "discarded question") {
					t.Fatal("unexpected compaction request")
				}
				if strings.Contains(req.HistoryPrefix, output) {
					return harnessservice.ErrContextLimit
				}
				if !strings.Contains(req.HistoryPrefix, "tool output omitted") || !strings.Contains(req.HistoryPrefix, "read_file") {
					t.Fatal("compaction lost the tool call or its result placeholder")
				}
				emit(harnessservice.Event{Type: harnessservice.EventNativeContext, SessionID: "compacted", Data: json.RawMessage(`[{"type":"compaction"}]`)})
				emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
				return nil
			}
			if err := f.run(t, f.codex.id, "owner", "resume"); err != nil {
				t.Fatal(err)
			}
			if len(f.codex.requests) != 2 || len(f.codex.exports) != 0 {
				t.Fatal("expected just the original turn and one successful follow-up")
			}
			got := f.codex.requests[1]
			if got.Prompt != "resume" {
				t.Fatal("current user request was combined with retained history")
			}
			if reject {
				if probes != 2 || got.ResumeID != "compacted" || !got.RestoreCompactedSession || got.HistoryPrefix != "" {
					t.Fatal("did not resume the isolated compacted checkpoint")
				}
				return
			}
			history, prompt, ok := harnessservice.SplitHistoryInput(got.HistoryPrefix)
			if probes != 0 || !got.Fork || got.NativeCheckpoint != "codex-turn-1" || got.ResumeID != "codex-native-1" ||
				!ok || prompt != "" || len(history.Records) != 4 || history.Records[0].Text != "oldest recovery message" || history.Records[2].Output != output || history.Records[3].Text != "newest retained message" {
				t.Fatal("expected the exact retained range on a checkpoint fork")
			}
		})
	}
}

func TestRewoundHistoryFitsEachReceiver(t *testing.T) {
	for _, descriptor := range harnessDescriptors(t) {
		t.Run(string(descriptor.ID), func(t *testing.T) {
			ctx := context.Background()
			f := newHandoffFixture(t)
			receiver := &switchingProvider{id: descriptor.ID, nativeCheckpoints: descriptor.Features.Sessions.Fork, noTokenizer: true}
			registry := harnessservice.NewRegistry()
			if err := registry.Register(receiver); err != nil {
				t.Fatal(err)
			}
			f.harnesses = registry
			f.policy = testHarnessPolicy{string(receiver.id): descriptor}
			if _, err := f.store.Update(ctx, f.id, func(m *chat.Meta) { m.ProjectID = "test-project" }); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, receiver.id, "", "completed task"); err != nil {
				t.Fatal(err)
			}
			f.rewindAfterToolResult(t, receiver.id, "", "large tool result")
			receiver.rejectMarkers = []string{"oldest recovery message", "large tool result"}
			if err := f.run(t, receiver.id, "", "replacement request"); err != nil {
				t.Fatal(err)
			}
			if len(receiver.rejectedPrompts) < 2 || len(receiver.requests) != 2 {
				t.Fatalf("rejected %d candidates, accepted %d turns", len(receiver.rejectedPrompts), len(receiver.requests))
			}
			full, reduced := receiver.rejectedPrompts[0], receiver.rejectedPrompts[1]
			if !strings.Contains(full, "large tool result") || strings.Contains(reduced, "large tool result") ||
				!strings.Contains(reduced, "tool output omitted") || !strings.Contains(reduced, "read_file") ||
				strings.Contains(full, "completed task") == descriptor.Features.Sessions.Fork {
				t.Fatal("incorrect recovery range or tool reduction")
			}
			got := receiver.requests[1]
			if got.Fork != descriptor.Features.Sessions.Fork || strings.Contains(got.Prompt, "oldest recovery message") ||
				!strings.Contains(got.Prompt, "newest retained message") || strings.Count(got.Prompt, "replacement request") != 1 {
				t.Fatal("incorrect retry session or retained history")
			}
			for _, candidate := range append(receiver.rejectedPrompts, got.Prompt) {
				if strings.Contains(candidate, "discarded question") {
					t.Fatal("replayed history beyond the rewind")
				}
			}
		})
	}
}

type handoffWindow int

func (w handoffWindow) ContextWindow(context.Context, string, string, harnessservice.ProviderID, string) (int, error) {
	return int(w), nil
}

func TestLocalHandoffFallbackRequiresGiverQuotaError(t *testing.T) {
	for _, quota := range []bool{false, true} {
		f := newHandoffFixture(t)
		f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses, Windows: handoffWindow(10000)})
		if err := f.run(t, harnessservice.ProviderClaude, "giver", "first"); err != nil {
			t.Fatal(err)
		}
		f.claude.rejectDirect = true
		f.claude.directText = strings.Repeat("x", 20000)
		f.claude.summaryErr = errors.New("unreadable checkpoint")
		if quota {
			f.claude.summaryErr = harnessservice.ErrCompactionQuota
		}
		err := f.run(t, harnessservice.ProviderCodex, "receiver", "continue")
		if !quota {
			if err == nil || len(f.codex.exports) != 0 {
				t.Fatal("unrelated giver error triggered receiver compaction")
			}
			continue
		}
		if err != nil || len(f.claude.exports) != 2 || len(f.codex.exports) != 0 || len(f.codex.requests) != 1 {
			t.Fatalf("handoff: %v", err)
		}
		got := f.codex.requests[0]
		if !strings.HasSuffix(got.Prompt, "continue") || !strings.Contains(got.Prompt, "history_excerpt") || len(got.Prompt) > 10000 || got.HistoryPrefix != "" {
			t.Fatal("receiver did not get the newest excerpt within its window")
		}
	}
}

func TestNativeOverflowCompactsOnceBeforeRetry(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harnessservice.ProviderClaude, "", "prior recipient turn"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harnessservice.ProviderCodex, "", "giver turn"); err != nil {
		t.Fatal(err)
	}
	f.codex.rejectDirect = true
	f.claude.rejectDirect = true
	if err := f.run(t, harnessservice.ProviderClaude, "", "next question"); err != nil {
		t.Fatal(err)
	}
	if f.codex.children != 1 {
		t.Fatalf("created %d children for the same source checkpoint", f.codex.children)
	}
	if len(f.codex.exports) != 2 || f.codex.exports[0].ContextOperation == harnessservice.CompactContext || f.codex.exports[1].ContextOperation != harnessservice.CompactContext {
		t.Fatalf("wrong export sequence: %+v", f.codex.exports)
	}
	if got := f.claude.requests[len(f.claude.requests)-1]; strings.Count(got.Prompt, "next question") != 1 || !strings.Contains(got.Prompt, "codex native history") {
		t.Fatal("incorrect compacted retry")
	}
}

func TestOverflowAfterToolExecutionNeverRetries(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harnessservice.ProviderCodex, "", "giver"); err != nil {
		t.Fatal(err)
	}
	f.codex.rejectDirect = true
	f.claude.rejectDirect = true
	f.claude.sideEffectsBeforeReject = true
	if err := f.run(t, harnessservice.ProviderClaude, "", "run once"); err == nil {
		t.Fatal("expected terminal error")
	}
	if len(f.codex.exports) != 1 || f.codex.exports[0].ContextOperation == harnessservice.CompactContext {
		t.Fatal("retried a turn that already executed tools")
	}
}

func TestQuotaBlockedGiverReducesBeforeOpeningReceiver(t *testing.T) {
	// Match the size of the production failure using the fixture model's tokenizer.
	const fullSize = 14_030_245
	for _, dst := range []harnessservice.ProviderID{harnessservice.ProviderCodex, harnessservice.ProviderClaude} {
		t.Run(string(dst), func(t *testing.T) {
			f := newHandoffFixture(t)
			giver, receiver := f.claude, f.codex
			if dst == harnessservice.ProviderClaude {
				giver, receiver = receiver, giver
			}
			f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses, Windows: handoffWindow(258400)})
			if err := f.run(t, giver.id, "giver", "earlier turn"); err != nil {
				t.Fatal(err)
			}
			giver.directRows, _ = json.Marshal([]any{
				map[string]any{"role": "user", "content": "original goal"},
				map[string]any{"type": "function_call", "call_id": "pair", "arguments": "keep arguments"},
				map[string]any{"type": "function_call_output", "call_id": "pair", "output": strings.Repeat("x", fullSize)},
				map[string]any{"role": "user", "content": "newest message"},
			})
			giver.summaryErr = harnessservice.ErrCompactionQuota
			giver.rejectDirect = true
			if err := f.run(t, dst, "receiver", "current request"); err != nil {
				t.Fatal(err)
			}
			if len(giver.exports) != 2 || giver.exports[1].ContextOperation != harnessservice.CompactContext || len(receiver.exports) != 0 || len(receiver.requests) != 1 {
				t.Fatal("incorrect giver or receiver invocations")
			}
			got := receiver.requests[0]
			for _, part := range []string{"original goal", "keep arguments", "tool output omitted", "newest message", "current request"} {
				if !strings.Contains(got.Prompt, part) {
					t.Fatalf("missing %q", part)
				}
			}
			if got.HistoryPrefix != "" || len(got.Prompt) > 258400 {
				t.Fatal("oversized payload reached receiver")
			}
		})
	}
}

func TestAllReceiversRetryConfirmedOverflowWithoutATokenizer(t *testing.T) {
	for _, id := range []harnessservice.ProviderID{harnessservice.ProviderCodex, harnessservice.ProviderClaude, harnessservice.ProviderKimi, harnessservice.ProviderID("minimax"), harnessservice.ProviderAntigravity} {
		t.Run(string(id), func(t *testing.T) {
			f := newHandoffFixture(t)
			giver, receiver := f.claude, f.codex
			switch id {
			case harnessservice.ProviderClaude:
				giver, receiver = receiver, giver
			case harnessservice.ProviderCodex:
			default:
				receiver = &switchingProvider{id: id}
				if err := f.harnesses.Register(receiver); err != nil {
					t.Fatal(err)
				}
			}
			receiver.noTokenizer = true
			receiver.rejectMarkers = []string{"oldest record", "original result"}
			giver.rejectDirect = true
			giver.summaryErr = harnessservice.ErrCompactionQuota
			giver.directRows = json.RawMessage(`[{"role":"user","content":"oldest record"},{"type":"function_call","call_id":"pair","arguments":"keep arguments"},{"type":"function_call_output","call_id":"pair","output":"original result"},{"role":"user","content":"latest record"}]`)
			if err := f.run(t, giver.id, "", "source"); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, id, "", "continue"); err != nil {
				t.Fatal(err)
			}
			if len(giver.exports) != 2 || len(receiver.exports) != 0 || len(receiver.rejectedPrompts) != 2 || len(receiver.requests) != 1 {
				t.Fatalf("giver exports=%d receiver exports=%d rejected=%d accepted=%d", len(giver.exports), len(receiver.exports), len(receiver.rejectedPrompts), len(receiver.requests))
			}
			full, stripped, accepted := receiver.rejectedPrompts[0], receiver.rejectedPrompts[1], receiver.requests[0].Prompt
			if !strings.Contains(full, "original result") || strings.Contains(stripped, "original result") || !strings.Contains(stripped, "tool output omitted") || !strings.Contains(stripped, "oldest record") {
				t.Fatal("full and reduced deliveries out of order")
			}
			if strings.Contains(accepted, "oldest record") || !strings.Contains(accepted, "keep arguments") || !strings.Contains(accepted, "latest record") || !strings.HasSuffix(accepted, "continue") {
				t.Fatal("wrong suffix or current request")
			}
		})
	}
}

func TestReturningReceiverResumesLargestCompactedForkOnce(t *testing.T) {
	f := newHandoffFixture(t)
	f.codex.nativeCheckpoints = true
	if err := f.run(t, f.codex.id, "", "original receiver message"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, f.claude.id, "", "switch to giver"); err != nil {
		t.Fatal(err)
	}
	f.policy = testHarnessPolicy{"codex": harnessDescriptor(t, harnessservice.ProviderCodex)}
	f.claude.rejectDirect, f.claude.summaryErr = true, harnessservice.ErrCompactionQuota
	var rows []map[string]string
	for i := 0; i < 15; i++ {
		rows = append(rows, map[string]string{"role": "user", "content": fmt.Sprintf("retained-%02d", i)})
	}
	f.claude.directRows, _ = json.Marshal(rows)
	f.codex.noTokenizer, f.codex.rejectMarkers = true, []string{"retained-00"}
	var probes []int
	f.codex.probeIncoming = func(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		if req.ContextOperation != harnessservice.CompactIncomingContext || req.Prompt != "" ||
			strings.Contains(req.HistoryPrefix, "actual request") || req.ResumeID != "codex-native-1" || req.NativeCheckpoint == "" || !req.Fork {
			t.Fatalf("unsafe probe on receiver %q at %q", req.ResumeID, req.NativeCheckpoint)
		}
		hist, prompt, ok := harnessservice.SplitHistoryInput(req.HistoryPrefix)
		if !ok || prompt != "" || len(hist.Records) != 1 {
			t.Fatal("missing staged history")
		}
		var kept []map[string]string
		if err := json.Unmarshal(hist.Records[0].Data, &kept); err != nil {
			t.Fatal(err)
		}
		n := len(kept)
		probes = append(probes, n)
		if n > 10 {
			emit(harnessservice.Event{Type: harnessservice.EventRunFailed, Subtype: "context_limit"})
			return harnessservice.ErrRunFailed
		}
		emit(harnessservice.Event{Type: harnessservice.EventNativeContext, SessionID: fmt.Sprintf("trial-%d", n), Data: json.RawMessage(`[{"type":"compaction","encrypted_content":"opaque"}]`)})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
		return nil
	}
	if err := f.run(t, f.codex.id, "", "actual request"); err != nil {
		t.Fatal(err)
	}
	if len(f.codex.requests) != 2 || !slices.Equal(probes, []int{15, 7, 11, 9, 10}) {
		t.Fatalf("user turns=%d native probes=%v", len(f.codex.requests), probes)
	}
	got := f.codex.requests[1]
	if got.ResumeID != "trial-10" || !got.RestoreCompactedSession || got.Fork || got.NativeCheckpoint != "" ||
		got.HistoryPrefix != "" || got.Prompt != "actual request" {
		t.Fatalf("incorrect final delivery on %q: %q", got.ResumeID, got.Prompt)
	}
}

func TestReceiverCanCompactWithAnAlreadyFullSession(t *testing.T) {
	f := newHandoffFixture(t)
	f.codex.contextTokens = 100
	if err := f.run(t, f.codex.id, "", "first"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, f.claude.id, "", "switch"); err != nil {
		t.Fatal(err)
	}
	f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses, Windows: handoffWindow(100)})
	f.claude.rejectDirect, f.claude.summaryErr = true, harnessservice.ErrCompactionQuota
	f.codex.probeIncoming = func(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		if req.ResumeID != "codex-native-1" || !req.Fork || req.Prompt != "" {
			t.Fatal("expected a trial on the occupied receiver")
		}
		emit(harnessservice.Event{Type: harnessservice.EventNativeContext, SessionID: "compacted", Data: json.RawMessage(`[{"type":"compaction"}]`)})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
		return nil
	}
	if err := f.run(t, f.codex.id, "", "resume"); err != nil {
		t.Fatal(err)
	}
	if got := f.codex.requests[1]; got.ResumeID != "compacted" || got.Prompt != "resume" {
		t.Fatal("did not use compacted session")
	}
}

func TestGiverCompactionCanStillOverflow(t *testing.T) {
	for _, native := range []bool{false, true} {
		t.Run(fmt.Sprintf("receiverRejection=%t", native), func(t *testing.T) {
			f := newHandoffFixture(t)
			f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses, Windows: handoffWindow(5000)})
			if err := f.run(t, f.codex.id, "giver", "earlier"); err != nil {
				t.Fatal(err)
			}
			f.codex.directText = strings.Repeat("D", 10000)
			f.codex.summaryText = strings.Repeat("S", 6500) + " newest fact"
			if native {
				f.claude.noTokenizer = true
				f.claude.rejectMarkers = []string{strings.Repeat("D", 100), strings.Repeat("S", 4000)}
			}
			if err := f.run(t, f.claude.id, "receiver", "use the updated context"); err != nil {
				t.Fatal(err)
			}
			if len(f.codex.exports) != 2 || f.codex.exports[0].ContextOperation != harnessservice.ReadContext || f.codex.exports[1].ContextOperation != harnessservice.CompactContext || len(f.claude.requests) != 1 {
				t.Fatal("giver compacted more than once or the receiver duplicated the turn")
			}
			input := f.claude.requests[0].Prompt
			if !strings.Contains(input, "history_excerpt") || !strings.Contains(input, "newest fact") || strings.Count(input, "use the updated context") != 1 || (!native && len(input) > 5000) {
				t.Fatal("reduction lost the newest compacted context or exceeded the model window")
			}
		})
	}
}

func TestHandoffStopsIfNoHistoryFits(t *testing.T) {
	for _, probe := range []bool{false, true} {
		t.Run(fmt.Sprintf("nativeProbe=%t", probe), func(t *testing.T) {
			f := newHandoffFixture(t)
			if err := f.run(t, f.claude.id, "", "previous turn"); err != nil {
				t.Fatal(err)
			}
			f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses, Windows: handoffWindow(20)})
			attempts := 0
			if probe {
				f.codex.probeIncoming = func(context.Context, harnessservice.RunRequest, func(harnessservice.Event)) error {
					attempts++
					return harnessservice.ErrContextLimit
				}
			}
			err := f.run(t, f.codex.id, "", "resume")
			if err == nil || !strings.Contains(err.Error(), "none of the retained history fits") || len(f.codex.requests) != 0 || probe && attempts == 0 {
				t.Fatalf("empty handoff: err=%v attempts=%d", err, attempts)
			}
		})
	}
}

type unavailableGiverAccount struct{}

func (unavailableGiverAccount) Resolve(context.Context, harnessservice.ProviderID, string) (string, error) {
	return "", errors.New("giver access denied")
}

func TestMissingNativeSourceUsesVerifiedBranchRange(t *testing.T) {
	for _, problem := range []string{"missing file", "read quota", "no export", "access denied", "invalid export"} {
		t.Run(problem, func(t *testing.T) {
			f := newHandoffFixture(t)
			if err := f.run(t, f.codex.id, "receiver", "receiver already knows this"); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, f.claude.id, "giver", "retained giver question"); err != nil {
				t.Fatal(err)
			}
			switch problem {
			case "missing file":
				f.claude.summaryErr = harnessservice.ErrSessionNotFound
			case "read quota":
				f.claude.summaryErr = harnessservice.ErrCompactionQuota
			case "no export":
				f.claude.noExport = true
			case "access denied":
				// Another chat member's giver account: its native
				// context is never read, Remote's records are handed over.
				f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses, Accounts: unavailableGiverAccount{}})
			case "invalid export":
				f.claude.directRows = json.RawMessage(`[{}]`)
			}
			err := f.run(t, f.codex.id, "receiver", "resume here")
			if problem == "access denied" && len(f.claude.exports) != 0 {
				t.Fatal("read the native context of an account the sender cannot use")
			}
			if problem == "invalid export" {
				if err == nil || len(f.codex.requests) != 1 {
					t.Fatal("untrusted source reached the receiver")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(f.codex.requests) != 2 {
				t.Fatal("incorrect receiver invocation count")
			}
			got := f.codex.requests[1]
			if got.ResumeID != "codex-native-1" || strings.Contains(got.Prompt, "receiver already knows this") || strings.Count(got.Prompt, "retained giver question") != 1 || strings.Count(got.Prompt, "resume here") != 1 || !strings.Contains(got.Prompt, "claude tests passed") {
				t.Fatal(got.Prompt)
			}
		})
	}
}

func TestReturnAfterRewindUsesOnlyVerifiedPrefixAndTail(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprintf("missingExport=%t", missing), func(t *testing.T) {
			f := newHandoffFixture(t)
			f.codex.nativeCheckpoints, f.claude.nativeCheckpoints = true, true
			if err := f.run(t, f.codex.id, "receiver", "already in receiver"); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, f.claude.id, "giver", "verified giver prompt"); err != nil {
				t.Fatal(err)
			}
			f.rewindAfterToolResult(t, f.claude.id, "giver", "partial tool output")
			if missing {
				f.claude.summaryErr = harnessservice.ErrSessionNotFound
			}
			f.policy = testHarnessPolicy{"codex": harnessDescriptor(t, harnessservice.ProviderCodex)}
			if err := f.run(t, f.codex.id, "receiver", "resume branch"); err != nil {
				t.Fatal(err)
			}
			got := f.codex.requests[1]
			if !got.Fork || got.NativeCheckpoint != "codex-turn-1" || len(f.claude.exports) != 1 || f.claude.exports[0].NativeCheckpoint != "claude-turn-1" {
				t.Fatal("did not use the retained receiver and giver boundaries")
			}
			want := "claude native history"
			if missing {
				want = "verified giver prompt"
			}
			for _, part := range []string{want, "oldest recovery message", "partial tool output", "newest retained message", "resume branch"} {
				if strings.Count(got.Prompt, part) != 1 {
					t.Fatalf("missing or duplicate %q", part)
				}
			}
			if strings.Contains(got.Prompt, "discarded question") || strings.Contains(got.Prompt, "already in receiver") {
				t.Fatal("included discarded or already delivered history")
			}
		})
	}
}

func TestInterruptedHandoffBetweenAccountsOfOneHarness(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, f.codex.id, "account-b", "old receiver turn"); err != nil {
		t.Fatal(err)
	}
	f.codex.nativeCheckpoints = true
	if err := f.run(t, f.codex.id, "account-a", "giver turn"); err != nil {
		t.Fatal(err)
	}
	f.codex.errorAfterInput = errors.New("disconnected")
	if err := f.run(t, f.codex.id, "account-a", "accepted account-a change"); err == nil {
		t.Fatal("expected interruption")
	}
	f.codex.errorAfterInput = nil
	if err := f.run(t, f.codex.id, "account-b", "continue"); err != nil {
		t.Fatal(err)
	}
	got := f.codex.requests[len(f.codex.requests)-1]
	src := f.codex.exports[len(f.codex.exports)-1]
	if got.AccountID != "account-b" || got.ResumeID != "codex-native-1" || src.AccountID != "account-a" || src.NativeCheckpoint != "codex-turn-2" || strings.Count(got.Prompt, "accepted account-a change") != 1 || strings.Contains(got.Prompt, "old receiver turn") {
		t.Fatal("incorrect account or retained range")
	}
}

// codexHistoryInput formats history as the Codex and MiniMax receivers do:
// the shared format, refused when it exceeds the 1 MiB of text the pinned
// Codex app-server accepts in one turn.
func codexHistoryInput(h harness.History, input string) (string, string, error) {
	const maxTurnInputChars = 1 << 20
	prompt, method, err := harnessservice.PromptWithHistory(h, input)
	if err == nil && len(prompt) > maxTurnInputChars && utf8.RuneCountInString(prompt) > maxTurnInputChars {
		return "", "", harnessservice.ErrPromptTransportLimit
	}
	return prompt, method, err
}

// harnessDescriptors returns the descriptor of every harness CLI compiled into
// Remote, in the order the server lists them.
func harnessDescriptors(t *testing.T) []harnessmodule.Descriptor {
	t.Helper()
	return harnesstest.Descriptors(t)
}

// harnessDescriptor returns one compiled-in harness CLI's descriptor.
func harnessDescriptor(t *testing.T, id harnessservice.ProviderID) harnessmodule.Descriptor {
	t.Helper()
	for _, descriptor := range harnessDescriptors(t) {
		if descriptor.ID == id {
			return descriptor
		}
	}
	t.Fatalf("no harness %q is compiled in", id)
	return harnessmodule.Descriptor{}
}

// lastErrorMessage returns the newest error the chat shows, or "".
func lastErrorMessage(t *testing.T, f *handoffFixture) string {
	t.Helper()
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Type == "error" {
			return events[i].Message
		}
	}
	return ""
}

// An error from before the CLI starts is Remote refusing the message, and
// says so; only an error from the CLI's run says the CLI exited.
func TestRunErrorsSayWhetherTheCLIStarted(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, f.claude.id, "", "previous turn"); err != nil {
		t.Fatal(err)
	}
	f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses, Windows: handoffWindow(20)})
	if err := f.run(t, f.codex.id, "", "a handoff that cannot fit"); err == nil {
		t.Fatal("the handoff was sent")
	}
	if got := lastErrorMessage(t, f); !strings.HasPrefix(got, "could not start codex: ") {
		t.Fatalf("refusal before the CLI started = %q", got)
	}
	f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: f.harnesses})
	f.codex.errorAfterInput = errors.New("socket closed")
	if err := f.run(t, f.codex.id, "", "a run that fails"); err == nil {
		t.Fatal("the failing run succeeded")
	}
	if got := lastErrorMessage(t, f); got != "codex exit: socket closed" {
		t.Fatalf("failure of the CLI's run = %q", got)
	}
}
