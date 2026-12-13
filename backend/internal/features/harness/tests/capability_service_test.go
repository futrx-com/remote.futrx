package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// capabilityCatalogTestProvider reports a catalog and records each request.
// It can hold each probe until release closes, and report a source and
// warning other than a clean live catalog.
type capabilityCatalogTestProvider struct {
	id         service.ProviderID
	reportedID service.ProviderID
	label      string
	source     service.CapabilitySource
	warning    string
	mu         sync.Mutex
	calls      int
	requests   []service.CapabilityRequest
	entered    chan<- struct{}
	release    <-chan struct{}
}

func (p *capabilityCatalogTestProvider) ID() service.ProviderID { return p.id }
func (p *capabilityCatalogTestProvider) Capabilities(ctx context.Context, req service.CapabilityRequest) (service.Capabilities, error) {
	p.mu.Lock()
	p.calls++
	p.requests = append(p.requests, req)
	p.mu.Unlock()
	if p.entered != nil {
		p.entered <- struct{}{}
	}
	if p.release != nil {
		select {
		case <-p.release:
		case <-ctx.Done():
			return service.Capabilities{Provider: p.id, Label: p.label}, ctx.Err()
		}
	}
	source := p.source
	if source == "" {
		source = service.CapabilitySourceLive
	}
	return service.Capabilities{
		Provider: capabilityFirstProviderID(p.reportedID, p.id), Label: p.label, Source: source, Warning: p.warning,
		Models: []service.ModelCapability{}, Modes: []service.CapabilityOption{},
	}, nil
}

// callCount returns how many probes the provider has answered.
func (p *capabilityCatalogTestProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func capabilityFirstProviderID(values ...service.ProviderID) service.ProviderID {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func TestCapabilityListAppliesOneConfiguredTimeoutPerProvider(t *testing.T) {
	provider := &capabilityCatalogTestProvider{
		id:      "slow-agent",
		label:   "Slow Agent",
		release: make(chan struct{}),
	}
	catalog := capability.New(
		capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{provider}},
		nil,
		nil,
		capability.Settings{
			CapabilityTimeout:          20 * time.Millisecond,
			CapabilityCacheTTL:         24 * time.Hour,
			DegradedCapabilityCacheTTL: 2 * time.Hour,
		},
	)

	started := time.Now()
	items, err := catalog.List(context.Background(), capability.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("capability discovery took %s despite configured timeout", elapsed)
	}
	if len(items) != 1 || items[0].Source != service.CapabilitySourceFallback || items[0].Warning == "" {
		t.Fatalf("timed-out capabilities = %#v", items)
	}
}

type capabilityCatalogTestRegistry struct {
	providers []service.CapabilityProvider
}

func (r capabilityCatalogTestRegistry) CapabilityProviders() []service.CapabilityProvider {
	return r.providers
}

type capabilityCatalogTestProjects struct {
	project project.Meta
}

type capabilityCatalogTestScopes map[service.ProviderID]map[module.ExecutionScope]bool

func (s capabilityCatalogTestScopes) SupportsScope(provider string, scope module.ExecutionScope) bool {
	return s[service.ProviderID(provider)][scope]
}

type capabilityCatalogTestModules map[service.ProviderID]module.Descriptor

func (m capabilityCatalogTestModules) Descriptor(provider string) (module.Descriptor, bool) {
	descriptor, ok := m[service.ProviderID(provider)]
	return descriptor, ok
}

func (m capabilityCatalogTestModules) SupportsScope(provider string, scope module.ExecutionScope) bool {
	descriptor, ok := m[service.ProviderID(provider)]
	if !ok {
		return false
	}
	for _, configured := range descriptor.ExecutionScopes {
		if configured == scope {
			return true
		}
	}
	return false
}

func (p capabilityCatalogTestProjects) Get(context.Context, project.ID) (project.Meta, error) {
	return p.project, nil
}

func (capabilityCatalogTestProjects) HasAccess(context.Context, project.ID, string) (bool, error) {
	return true, nil
}

func TestCapabilityListUsesRegistryOrderProjectContainerAndSharedCache(t *testing.T) {
	claude := &capabilityCatalogTestProvider{id: service.ProviderClaude, label: "Claude"}
	codex := &capabilityCatalogTestProvider{id: service.ProviderCodex, label: "Codex"}
	registry := capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{claude, codex}}
	catalog := capability.New(registry, capabilityCatalogTestProjects{project: project.Meta{
		ID: "abcd", ContainerName: "remote-abcd", Status: project.StatusRunning,
	}}, nil, capabilityTestSettings())

	for call := 0; call < 2; call++ {
		items, err := catalog.List(context.Background(), capability.ListQuery{ProjectID: "abcd"})
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 2 || items[0].Provider != service.ProviderClaude || items[1].Provider != service.ProviderCodex {
			t.Fatalf("items = %+v", items)
		}
	}
	if claude.calls != 1 || codex.calls != 1 {
		t.Fatalf("capability calls = claude:%d codex:%d", claude.calls, codex.calls)
	}
	if got := claude.requests[0].ContainerName; got != "remote-abcd" {
		t.Fatalf("container name = %q", got)
	}

	if _, err := catalog.List(context.Background(), capability.ListQuery{ProjectID: "abcd", Refresh: true}); err != nil {
		t.Fatal(err)
	}
	if claude.calls != 2 || codex.calls != 2 {
		t.Fatalf("refreshed capability calls = claude:%d codex:%d", claude.calls, codex.calls)
	}
}

func TestCapabilityListOnlyDiscoversProvidersDeclaredForRequestedScope(t *testing.T) {
	host := &capabilityCatalogTestProvider{id: "host-agent", label: "Host"}
	projectAgent := &capabilityCatalogTestProvider{id: "project-agent", label: "Project"}
	catalog := capability.New(
		capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{host, projectAgent}},
		capabilityCatalogTestProjects{project: project.Meta{ID: "abcd", ContainerName: "remote-abcd"}},
		nil,
		capabilityTestSettings(),
		capability.WithScopePolicy(capabilityCatalogTestScopes{
			"host-agent":    {module.ScopeHost: true},
			"project-agent": {module.ScopeProject: true},
		}),
	)

	hostItems, err := catalog.List(context.Background(), capability.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(hostItems) != 1 || hostItems[0].Provider != "host-agent" {
		t.Fatalf("host capabilities = %#v", hostItems)
	}
	projectItems, err := catalog.List(context.Background(), capability.ListQuery{ProjectID: "abcd"})
	if err != nil {
		t.Fatal(err)
	}
	if len(projectItems) != 1 || projectItems[0].Provider != "project-agent" {
		t.Fatalf("project capabilities = %#v", projectItems)
	}
	if host.calls != 1 || projectAgent.calls != 1 {
		t.Fatalf("scope-filtered calls = host:%d project:%d", host.calls, projectAgent.calls)
	}
}

func TestCapabilityListUsesModuleIdentityAndPublishesDefensiveMetadata(t *testing.T) {
	provider := &capabilityCatalogTestProvider{id: "future-agent", reportedID: "wrong-agent", label: "Adapter Label"}
	modules := capabilityCatalogTestModules{"future-agent": {
		ID:               "future-agent",
		Label:            "Future Agent",
		Default:          true,
		ExecutionScopes:  []module.ExecutionScope{module.ScopeHost},
		Auth:             module.AuthExternal,
		AuthInstructions: "Run future-agent login.",
		Features: module.Features{
			Sessions:          module.SessionSupport{Resume: true},
			Skills:            module.SkillsInstructions,
			ApplicationTools:  true,
			ExecutionPolicies: true,
		},
	}}
	catalog := capability.New(
		capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{provider}},
		nil,
		nil,
		capabilityTestSettings(),
		capability.WithModulePolicy(modules),
	)
	items, err := catalog.List(context.Background(), capability.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("capabilities = %#v", items)
	}
	got := items[0]
	if got.Provider != "future-agent" || got.Label != "Future Agent" || !got.Default ||
		len(got.ExecutionScopes) != 1 || got.ExecutionScopes[0] != "host" ||
		got.Authentication.Mode != "external" || got.Authentication.Instructions != "Run future-agent login." ||
		!got.Features.Sessions.Resume || got.Features.Skills != "instructions" || !got.Features.ApplicationTools ||
		!got.Features.ExecutionPolicies || got.Features.StreamingPresentation != "tokens" {
		t.Fatalf("decorated capabilities = %#v", got)
	}
	items[0].ExecutionScopes[0] = "changed"
	cached, err := catalog.List(context.Background(), capability.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if cached[0].ExecutionScopes[0] != "host" {
		t.Fatalf("cached metadata mutated through response: %#v", cached[0])
	}
}

// TestCapabilityStreamingPresentationFollowsModulePolicy checks, through List
// with a module policy, that a provider declaring block streaming is
// published as blocks and one declaring nothing as tokens.
func TestCapabilityStreamingPresentationFollowsModulePolicy(t *testing.T) {
	host := []module.ExecutionScope{module.ScopeHost}
	modules := capabilityCatalogTestModules{
		"block-agent": {
			ID:              "block-agent",
			ExecutionScopes: host,
			Features:        module.Features{StreamingPresentation: module.StreamingBlocks},
		},
		"token-agent": {ID: "token-agent", ExecutionScopes: host},
	}
	catalog := capability.New(
		capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{
			&capabilityCatalogTestProvider{id: "block-agent"},
			&capabilityCatalogTestProvider{id: "token-agent"},
		}},
		nil,
		nil,
		capabilityTestSettings(),
		capability.WithModulePolicy(modules),
	)
	items, err := catalog.List(context.Background(), capability.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("capabilities = %#v", items)
	}
	for index, testCase := range []struct {
		provider service.ProviderID
		want     string
	}{
		{provider: "block-agent", want: "blocks"},
		{provider: "token-agent", want: "tokens"},
	} {
		capabilities := items[index]
		if capabilities.Provider != testCase.provider {
			t.Fatalf("capabilities[%d] provider = %q, want %q", index, capabilities.Provider, testCase.provider)
		}
		if capabilities.Features.StreamingPresentation != testCase.want {
			t.Fatalf("provider %q streaming presentation = %q, want %q", testCase.provider, capabilities.Features.StreamingPresentation, testCase.want)
		}
	}
}

func TestCapabilityListCoalescesOnlyOverlappingRequests(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	provider := &capabilityCatalogTestProvider{
		id: service.ProviderClaude, label: "Claude", entered: entered, release: release,
	}
	catalog := capability.New(capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{provider}}, nil, nil, capabilityTestSettings())
	firstDone := make(chan error, 1)
	go func() {
		_, err := catalog.List(context.Background(), capability.ListQuery{})
		firstDone <- err
	}()
	<-entered

	waiterCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := catalog.List(waiterCtx, capability.ListQuery{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("overlapping waiter error = %v", err)
	}
	provider.mu.Lock()
	calls := provider.calls
	provider.mu.Unlock()
	if calls != 1 {
		t.Fatalf("overlapping capability calls = %d", calls)
	}

	close(release)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.List(context.Background(), capability.ListQuery{}); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	calls = provider.calls
	provider.mu.Unlock()
	if calls != 1 {
		t.Fatalf("cached capability calls = %d", calls)
	}
	if _, err := catalog.List(context.Background(), capability.ListQuery{Refresh: true}); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	calls = provider.calls
	provider.mu.Unlock()
	if calls != 2 {
		t.Fatalf("refreshed capability calls = %d", calls)
	}
}

// TestCapabilityCatalogTTLUsesShortRetryForDegradedResults checks, through
// List, that a fully live catalog is kept for the live TTL while a fallback
// catalog, or a live one with a warning, is kept only for the degraded TTL.
// The degraded TTL is a millisecond so the test can outwait it; the live TTL
// is a day, so a live catalog must still be cached afterwards.
func TestCapabilityCatalogTTLUsesShortRetryForDegradedResults(t *testing.T) {
	for name, testCase := range map[string]struct {
		source    service.CapabilitySource
		warning   string
		wantCalls int
	}{
		"live":     {source: service.CapabilitySourceLive, wantCalls: 1},
		"fallback": {source: service.CapabilitySourceFallback, wantCalls: 2},
		"warning":  {source: service.CapabilitySourceLive, warning: "partial", wantCalls: 2},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &capabilityCatalogTestProvider{
				id: service.ProviderClaude, label: "Claude", source: testCase.source, warning: testCase.warning,
			}
			catalog := capability.New(
				capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{provider}},
				nil,
				nil,
				capability.Settings{
					CapabilityTimeout:          30 * time.Second,
					CapabilityCacheTTL:         24 * time.Hour,
					DegradedCapabilityCacheTTL: time.Millisecond,
				},
			)
			if _, err := catalog.List(context.Background(), capability.ListQuery{}); err != nil {
				t.Fatal(err)
			}
			time.Sleep(20 * time.Millisecond)
			if _, err := catalog.List(context.Background(), capability.ListQuery{}); err != nil {
				t.Fatal(err)
			}
			if calls := provider.callCount(); calls != testCase.wantCalls {
				t.Fatalf("%s catalog probes after the degraded TTL = %d, want %d", name, calls, testCase.wantCalls)
			}
		})
	}
}

func capabilityTestSettings() capability.Settings {
	return capability.Settings{
		CapabilityTimeout:          30 * time.Second,
		CapabilityCacheTTL:         24 * time.Hour,
		DegradedCapabilityCacheTTL: 2 * time.Hour,
	}
}

// capabilityTestContainerStates answers each State call with the next state,
// repeating the last.
type capabilityTestContainerStates struct {
	mu     sync.Mutex
	states []projectservice.ContainerState
}

func (s *capabilityTestContainerStates) State(context.Context, string) (projectservice.ContainerState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[0]
	if len(s.states) > 1 {
		s.states = s.states[1:]
	}
	return state, nil
}

func TestCapabilityCatalogOfAStoppedContainerIsKeptOnlyBriefly(t *testing.T) {
	for name, testCase := range map[string]struct {
		states    []projectservice.ContainerState
		wantCalls int
	}{
		// The fallback of a CLI that fails in a running container keeps the
		// degraded TTL.
		"running":           {states: []projectservice.ContainerState{project.ContainerStateRunning}, wantCalls: 1},
		"stopped":           {states: []projectservice.ContainerState{project.ContainerStateStopped}, wantCalls: 2},
		"missing":           {states: []projectservice.ContainerState{project.ContainerStateMissing}, wantCalls: 2},
		"stopped meanwhile": {states: []projectservice.ContainerState{project.ContainerStateRunning, project.ContainerStateStopped, project.ContainerStateRunning}, wantCalls: 2},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &capabilityCatalogTestProvider{
				id: service.ProviderClaude, label: "Claude", source: service.CapabilitySourceFallback, warning: "could not be read",
			}
			catalog := capability.New(
				capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{provider}},
				capabilityCatalogTestProjects{project: project.Meta{ID: "p1", ContainerName: "remote-p1"}},
				nil,
				capability.Settings{
					CapabilityTimeout:          30 * time.Second,
					CapabilityCacheTTL:         24 * time.Hour,
					DegradedCapabilityCacheTTL: 2 * time.Hour,
					TransientCacheTTL:          time.Millisecond,
				},
				capability.WithContainerStates(&capabilityTestContainerStates{states: testCase.states}),
			)
			for range 2 {
				if _, err := catalog.List(context.Background(), capability.ListQuery{ProjectID: "p1"}); err != nil {
					t.Fatal(err)
				}
				time.Sleep(20 * time.Millisecond)
			}
			if calls := provider.callCount(); calls != testCase.wantCalls {
				t.Fatalf("probes = %d, want %d", calls, testCase.wantCalls)
			}
		})
	}
}

func TestCapabilityCatalogOfATimedOutProbeIsKeptOnlyBriefly(t *testing.T) {
	// The provider answers only when its probe runs out of time, as a CLI on
	// a busy host does.
	provider := &capabilityCatalogTestProvider{id: service.ProviderClaude, label: "Claude", release: make(chan struct{})}
	catalog := capability.New(
		capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{provider}},
		nil,
		nil,
		capability.Settings{
			CapabilityTimeout:          10 * time.Millisecond,
			CapabilityCacheTTL:         24 * time.Hour,
			DegradedCapabilityCacheTTL: 2 * time.Hour,
			TransientCacheTTL:          time.Millisecond,
		},
	)
	for range 2 {
		if _, err := catalog.List(context.Background(), capability.ListQuery{}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if calls := provider.callCount(); calls != 2 {
		t.Fatalf("probes = %d, want 2", calls)
	}
}
