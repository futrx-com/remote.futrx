package tests

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// The emitter the host binds into a backend is reachable only across the
// process boundary, so publications are validated here the way an
// application makes them: from inside a running backend.

type hostRecordingSink struct {
	mu     sync.Mutex
	events []api.Event
}

func (s *hostRecordingSink) Publish(_ context.Context, event api.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	event.Payload = append(json.RawMessage(nil), event.Payload...)
	s.events = append(s.events, event)
}

func (s *hostRecordingSink) last() (api.Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.events) == 0 {
		return api.Event{}, false
	}
	return s.events[len(s.events)-1], true
}

func (s *hostRecordingSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

func hostPublishingInstance() api.Instance {
	return api.Instance{
		ID:            "instance-1",
		ApplicationID: "hello-remote",
		Scope:         applications.ScopeProject,
		ProjectID:     "project-1",
		Publishers: []api.PublisherDeclaration{{
			Name: "greetings",
			Events: []api.EventDeclaration{{
				Name: "greeted", Version: 1,
			}},
		}},
	}
}

const hostEventBackendSource = `package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"sync"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

type backend struct {
	emitter  applications.EventEmitter
	turns    applications.AgentTurns
	mu       sync.Mutex
	received []applications.Event
}

// emitted is a publication as a test asks for it. The payload is raw text so
// it can be malformed, and absent to omit it.
type emitted struct {
	Publisher string
	Event     string
	Version   int
	Payload   *string
}

func (b *backend) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{APIVersion: applications.APIVersion}, nil
}

func (b *backend) Init(applications.Instance) error {
	return b.emitter.Emit(applications.Publication{
		Publisher: "greetings", Event: "greeted", Version: 1,
		Payload: json.RawMessage("{\"stage\":\"init\"}"),
	})
}

func (b *backend) Handle(request applications.Request) (applications.Response, error) {
	switch request.Path {
	case "publish":
		err := b.emitter.Emit(applications.Publication{
			Publisher: "greetings", Event: "greeted", Version: 1,
			Payload: json.RawMessage("{\"message\":\"hello\"}"),
		})
		if err != nil { return applications.Errorf(http.StatusBadRequest, "%v", err), nil }
		return applications.Text(http.StatusNoContent, ""), nil
	case "emit":
		var in emitted
		if err := json.Unmarshal(request.Body, &in); err != nil {
			return applications.Errorf(http.StatusBadRequest, "%v", err), nil
		}
		publication := applications.Publication{Publisher: in.Publisher, Event: in.Event, Version: in.Version}
		if in.Payload != nil {
			publication.Payload = json.RawMessage(*in.Payload)
		}
		if err := b.emitter.Emit(publication); err != nil {
			return applications.Errorf(http.StatusUnprocessableEntity, "%v", err), nil
		}
		return applications.Text(http.StatusNoContent, ""), nil
	case "agent":
		turn, err := b.turns.Start(applications.AgentTurnRequest{
			RequestID: "request-1", ChatID: "chat-1",
			OwnerEmail: request.Caller.Email, Prompt: string(request.Body),
		})
		if err != nil {
			return applications.Errorf(http.StatusBadGateway, "%v", err), nil
		}
		return applications.JSON(http.StatusOK, turn), nil
	case "received":
		b.mu.Lock()
		defer b.mu.Unlock()
		return applications.JSON(http.StatusOK, b.received), nil
	case "pid":
		return applications.JSON(http.StatusOK, map[string]any{"pid": os.Getpid()}), nil
	}
	return applications.Errorf(http.StatusNotFound, "not found"), nil
}

func (b *backend) OnEvent(event applications.Event) error {
	switch event.Name {
	case "hang":
		select {}
	case "fail":
		return errors.New("handler refused the event")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.received = append(b.received, event)
	return nil
}

func main() {
	rpc.ServeWithRuntime(func(runtime applications.Runtime) applications.Backend {
		return &backend{emitter: runtime.Events, turns: runtime.AgentTurns}
	})
}
`

// hostEventHost starts the publishing instance of the event backend over a
// fresh host and returns the host and the bus it publishes to.
func hostEventHost(t *testing.T) (*backendhost.Host, api.Instance, *hostRecordingSink) {
	t.Helper()
	sink := &hostRecordingSink{}
	spec := hostPublishingInstance()
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{spec.ApplicationID: hostSourceFS(hostEventBackendSource)}),
		backendhost.Options{Events: sink})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if _, err := host.Ensure(ctx, spec); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	return host, spec, sink
}

// hostEmit asks the backend to publish one publication and returns the
// error the backend's emitter reported, or "" when it was accepted.
func hostEmit(t *testing.T, host *backendhost.Host, spec api.Instance, publication api.Publication, omitPayload bool) string {
	t.Helper()
	request := map[string]any{
		"publisher": publication.Publisher,
		"event":     publication.Event,
		"version":   publication.Version,
	}
	if !omitPayload {
		request["payload"] = string(publication.Payload)
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	response := hostCall(t, host, spec, api.Request{Method: "POST", Path: "emit", Body: body})
	switch response.Status {
	case http.StatusNoContent:
		return ""
	case http.StatusUnprocessableEntity:
		var refusal struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(response.Body, &refusal); err != nil || refusal.Error == "" {
			t.Fatalf("emit refusal %s: %v", response.Body, err)
		}
		return refusal.Error
	}
	t.Fatalf("emit = %d %s", response.Status, response.Body)
	return ""
}

func TestInstancePublisherValidatesAndStampsPublication(t *testing.T) {
	host, spec, sink := hostEventHost(t)

	if refused := hostEmit(t, host, spec, api.Publication{
		Publisher: "greetings",
		Event:     "greeted",
		Version:   1,
		Payload:   json.RawMessage(`{"message":"hello"}`),
	}, false); refused != "" {
		t.Fatalf("publish: %s", refused)
	}

	event, ok := sink.last()
	if !ok {
		t.Fatal("event was not sent to the bus")
	}
	// The source is stamped by the host from the instance it launched; the
	// backend has no say in it.
	if event.Source.ApplicationID != "hello-remote" ||
		event.Source.InstanceID != "instance-1" ||
		event.Source.Scope != applications.ScopeProject ||
		event.Source.ProjectID != "project-1" ||
		event.Source.Publisher != "applications.hello-remote.greetings" {
		t.Fatalf("source = %+v", event.Source)
	}
	if event.Name != "greeted" || event.Version != 1 {
		t.Fatalf("event = %+v", event)
	}
	if string(event.Payload) != `{"message":"hello"}` {
		t.Fatalf("payload = %s", event.Payload)
	}
}

func TestInstancePublisherRejectsUndeclaredOrInvalidPublications(t *testing.T) {
	tooLarge := make(json.RawMessage, api.MaxEventPayloadBytes+1)
	copy(tooLarge, `{"value":"`)
	for index := len(`{"value":"`); index < len(tooLarge)-2; index++ {
		tooLarge[index] = 'x'
	}
	copy(tooLarge[len(tooLarge)-2:], `"}`)

	tests := []struct {
		name        string
		publication api.Publication
		want        string
	}{
		{
			name:        "publisher",
			publication: api.Publication{Publisher: "other", Event: "greeted", Version: 1, Payload: json.RawMessage(`{}`)},
			want:        "not declared",
		},
		{
			name:        "event",
			publication: api.Publication{Publisher: "greetings", Event: "other", Version: 1, Payload: json.RawMessage(`{}`)},
			want:        "not declared",
		},
		{
			name:        "version",
			publication: api.Publication{Publisher: "greetings", Event: "greeted", Version: 2, Payload: json.RawMessage(`{}`)},
			want:        "not declared",
		},
		{
			name:        "malformed JSON",
			publication: api.Publication{Publisher: "greetings", Event: "greeted", Version: 1, Payload: json.RawMessage(`{"`)},
			want:        "valid JSON",
		},
		{
			name:        "array payload",
			publication: api.Publication{Publisher: "greetings", Event: "greeted", Version: 1, Payload: json.RawMessage(`[]`)},
			want:        "JSON object",
		},
		{
			name:        "null payload",
			publication: api.Publication{Publisher: "greetings", Event: "greeted", Version: 1, Payload: json.RawMessage(`null`)},
			want:        "JSON object",
		},
		{
			// The SDK's side of the callback refuses this before it is sent;
			// either way it never reaches the bus.
			name:        "oversize payload",
			publication: api.Publication{Publisher: "greetings", Event: "greeted", Version: 1, Payload: tooLarge},
			want:        "exceeds 65536 bytes",
		},
	}

	host, spec, sink := hostEventHost(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			before := sink.count()
			refused := hostEmit(t, host, spec, test.publication, false)
			if refused == "" || !strings.Contains(refused, test.want) {
				t.Fatalf("error = %q, want %q", refused, test.want)
			}
			if sink.count() != before {
				t.Fatal("invalid publication reached the event bus")
			}
		})
	}
}

func TestInstancePublisherUsesEmptyObjectForAnOmittedPayload(t *testing.T) {
	host, spec, sink := hostEventHost(t)
	if refused := hostEmit(t, host, spec, api.Publication{
		Publisher: "greetings",
		Event:     "greeted",
		Version:   1,
	}, true); refused != "" {
		t.Fatalf("publish: %s", refused)
	}
	event, _ := sink.last()
	if string(event.Payload) != `{}` {
		t.Fatalf("payload = %s, want {}", event.Payload)
	}
}

func TestHostCarriesEventsBothWaysAcrossTheBackendProcess(t *testing.T) {
	sink := &hostRecordingSink{}
	host, _ := hostNewHost(t,
		hostCatalogOf(map[string]fs.FS{"event-application": hostSourceFS(hostEventBackendSource)}),
		backendhost.Options{Events: sink},
	)
	spec := hostInstance("event-application", "event-instance")
	spec.Publishers = hostPublishingInstance().Publishers
	spec.Subscriptions = []api.Subscription{{
		Publisher: "remote.applications",
		Events:    []string{"started", "fail"},
	}}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	descriptor, err := host.Ensure(ctx, spec)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if !descriptor.PublishesEvents || !descriptor.SubscribesEvents {
		t.Fatalf("capabilities = %+v", descriptor)
	}
	initialized, ok := sink.last()
	if !ok || string(initialized.Payload) != `{"stage":"init"}` {
		t.Fatalf("event runtime was not bound before Backend.Init: %+v", initialized)
	}

	response, err := host.Call(ctx, spec, api.Request{Path: "publish"})
	if err != nil || response.Status != http.StatusNoContent {
		t.Fatalf("publish response = %+v, error = %v", response, err)
	}
	published, ok := sink.last()
	if !ok || published.Source.Publisher != "applications.event-application.greetings" {
		t.Fatalf("published event = %+v", published)
	}

	delivered := api.Event{
		Source: api.EventSource{ApplicationID: "remote", Publisher: "remote.applications"},
		Name:   "started", Version: 1, Payload: json.RawMessage(`{"applicationId":"hello-remote"}`),
	}
	if err := host.Notify(ctx, spec, delivered); err != nil {
		t.Fatalf("notify: %v", err)
	}
	response, err = host.Call(ctx, spec, api.Request{Path: "received"})
	if err != nil || !strings.Contains(string(response.Body), `"name":"started"`) {
		t.Fatalf("received response = %s, error = %v", response.Body, err)
	}

	// A handler that refuses an event reports it without costing the process.
	before := hostPID(t, hostCall(t, host, spec, api.Request{Path: "pid"}))
	refused := delivered
	refused.Name = "fail"
	if err := host.Notify(ctx, spec, refused); err == nil || !strings.Contains(err.Error(), "handler refused the event") {
		t.Fatalf("notify of a refused event = %v", err)
	}
	if after := hostPID(t, hostCall(t, host, spec, api.Request{Path: "pid"})); after != before {
		t.Fatalf("a refused event restarted the backend: %d then %d", before, after)
	}
}

func TestHostRejectsDeclaredPublishersWithoutRuntimeEvents(t *testing.T) {
	host, _ := hostNewHost(t,
		hostCatalogOf(map[string]fs.FS{"missing-event-runtime": hostSourceFS(hostTestBackendSource)}),
		backendhost.Options{Events: &hostRecordingSink{}},
	)
	spec := hostInstance("missing-event-runtime", "missing-event-runtime-instance")
	spec.Publishers = hostPublishingInstance().Publishers

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, err := host.Ensure(ctx, spec)
	if err == nil || !strings.Contains(err.Error(), "did not request application runtime events") {
		t.Fatalf("ensure error = %v, want missing runtime rejection", err)
	}
}

func TestTimedOutEventKillsAndLazilyReinitializesBackend(t *testing.T) {
	sink := &hostRecordingSink{}
	host, _ := hostNewHost(t,
		hostCatalogOf(map[string]fs.FS{"event-timeout-application": hostSourceFS(hostEventBackendSource)}),
		backendhost.Options{Events: sink},
	)
	spec := hostInstance("event-timeout-application", "event-timeout-instance")
	spec.Publishers = hostPublishingInstance().Publishers
	spec.Subscriptions = []api.Subscription{{
		Publisher: "remote.applications",
		Events:    []string{"hang"},
	}}

	before := hostPID(t, hostCall(t, host, spec, api.Request{Path: "pid"}))
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	err := host.Notify(ctx, spec, api.Event{
		Source: api.EventSource{ApplicationID: "remote", Publisher: "remote.applications"},
		Name:   "hang", Version: 1, Payload: json.RawMessage(`{}`),
	})
	cancel()
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("notify error = %v, want timeout", err)
	}
	if hostProcessAlive(before) {
		t.Fatalf("timed-out backend %d is still running", before)
	}

	after := hostPID(t, hostCall(t, host, spec, api.Request{Path: "pid"}))
	if after == before {
		t.Fatalf("timed-out backend reused pid %d", after)
	}
	response := hostCall(t, host, spec, api.Request{Path: "publish"})
	if response.Status != http.StatusNoContent {
		t.Fatalf("publish after restart = %+v", response)
	}
	if event, ok := sink.last(); !ok || event.Source.Publisher != "applications.event-timeout-application.greetings" {
		t.Fatalf("publisher was not reinitialized after restart: %+v", event)
	}
}

// hostAgentTurns records the agent turns a backend starts.
type hostAgentTurns struct {
	mu        sync.Mutex
	instances []string
	requests  []api.AgentTurnRequest
}

var _ service.AgentTurnsFactory = (*hostAgentTurns)(nil)

func (f *hostAgentTurns) AgentTurnsForInstance(instanceID string) api.AgentTurns {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.instances = append(f.instances, instanceID)
	return hostInstanceTurns{factory: f, instanceID: instanceID}
}

type hostInstanceTurns struct {
	factory    *hostAgentTurns
	instanceID string
}

func (t hostInstanceTurns) Start(request api.AgentTurnRequest) (api.AgentTurn, error) {
	t.factory.mu.Lock()
	defer t.factory.mu.Unlock()
	t.factory.requests = append(t.factory.requests, request)
	return api.AgentTurn{RequestID: request.RequestID, ChatID: request.ChatID, Status: "running", Output: t.instanceID}, nil
}

func (hostInstanceTurns) Read(api.AgentTurnQuery) (api.AgentTurn, error) {
	return api.AgentTurn{}, api.ErrAgentTurnNotFound
}

func (hostInstanceTurns) Forget(string) error { return nil }

// A backend that asks for agent turns gets the ones bound to its instance, and
// only once the server has an agent runtime to give it.
func TestHostBindsAgentTurnsIntoBackendsThatRequestThem(t *testing.T) {
	sink := &hostRecordingSink{}
	host, _ := hostNewHost(t,
		hostCatalogOf(map[string]fs.FS{"agent-application": hostSourceFS(hostEventBackendSource)}),
		backendhost.Options{Events: sink},
	)
	spec := hostInstance("agent-application", "agent-instance")
	spec.Publishers = hostPublishingInstance().Publishers
	spec.AgentTurns = true

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if _, err := host.Ensure(ctx, spec); err == nil || !strings.Contains(err.Error(), "application agent runtime unavailable") {
		t.Fatalf("ensure without an agent runtime = %v", err)
	}

	turns := &hostAgentTurns{}
	host.SetAgentTurns(turns)
	response := hostCall(t, host, spec, api.Request{
		Method: "POST", Path: "agent", Body: []byte("summarize"),
		Caller: api.Caller{Email: "owner@example.com"},
	})
	if response.Status != http.StatusOK || !strings.Contains(string(response.Body), `"output":"agent-instance"`) {
		t.Fatalf("agent response = %d %s", response.Status, response.Body)
	}
	turns.mu.Lock()
	defer turns.mu.Unlock()
	if len(turns.instances) != 1 || turns.instances[0] != spec.ID {
		t.Errorf("agent turns bound for %v, want [%s]", turns.instances, spec.ID)
	}
	if len(turns.requests) != 1 || turns.requests[0].Prompt != "summarize" || turns.requests[0].OwnerEmail != "owner@example.com" {
		t.Errorf("agent requests = %+v", turns.requests)
	}

	// Without its declared publications bound, the backend's own Init fails, and
	// the host reports it.
	unbound := hostInstance("agent-application", "agent-unbound")
	if _, err := host.Ensure(ctx, unbound); err == nil || !strings.Contains(err.Error(), "initialize backend agent-application") {
		t.Fatalf("ensure with a failing Init = %v", err)
	}
}

// The host refuses, before Init, any capability the instance declares that the
// server or the backend cannot honour.
func TestHostRefusesCapabilitiesItCannotBind(t *testing.T) {
	host, _ := hostNewHost(t,
		hostCatalogOf(map[string]fs.FS{"plain-application": hostSourceFS(hostTestBackendSource)}),
		backendhost.Options{},
	)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	publishing := hostInstance("plain-application", "plain-publishing")
	publishing.Publishers = hostPublishingInstance().Publishers
	if _, err := host.Ensure(ctx, publishing); err == nil || !strings.Contains(err.Error(), "event bus unavailable") {
		t.Errorf("publishers without an event bus = %v", err)
	}

	subscribing := hostInstance("plain-application", "plain-subscribing")
	subscribing.Subscriptions = []api.Subscription{{Publisher: "remote.applications", Events: []string{"started"}}}
	if _, err := host.Ensure(ctx, subscribing); err == nil || !strings.Contains(err.Error(), "does not implement api.EventSubscriber") {
		t.Errorf("subscriptions without a subscriber = %v", err)
	}

	agent := hostInstance("plain-application", "plain-agent")
	agent.AgentTurns = true
	if _, err := host.Ensure(ctx, agent); err == nil || !strings.Contains(err.Error(), "application agent runtime unavailable") {
		t.Errorf("agent turns without a runtime = %v", err)
	}
	host.SetAgentTurns(&hostAgentTurns{})
	if _, err := host.Ensure(ctx, agent); err == nil || !strings.Contains(err.Error(), "bind agent turns") {
		t.Errorf("agent turns for a backend that did not request them = %v", err)
	}

	plain := hostInstance("plain-application", "plain")
	if _, err := host.Ensure(ctx, plain); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if err := host.Notify(ctx, plain, api.Event{Name: "started"}); err == nil ||
		!strings.Contains(err.Error(), "does not implement api.EventSubscriber") {
		t.Errorf("notify of a backend that subscribes to nothing = %v", err)
	}
}
