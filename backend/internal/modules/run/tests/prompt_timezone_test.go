package tests

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	service "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

// captureProvider records the request of every run so a test can read the
// prompt the harness actually received.
type captureProvider struct {
	mu       sync.Mutex
	requests []harnessservice.RunRequest
}

func (*captureProvider) ID() harnessservice.ProviderID { return harnessservice.ProviderClaude }

func (*captureProvider) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{}, nil
}

func (p *captureProvider) Run(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	p.mu.Lock()
	p.requests = append(p.requests, req)
	p.mu.Unlock()
	now := time.Now().UnixMilli()
	emit(harnessservice.Event{T: now, Type: harnessservice.EventAssistantTextDelta, Text: "done"})
	emit(harnessservice.Event{T: now, Type: harnessservice.EventRunCompleted})
	return nil
}

// lastPrompt returns the prompt of the newest run.
func (p *captureProvider) lastPrompt(t *testing.T) string {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.requests) == 0 {
		t.Fatal("no run reached the harness")
	}
	return p.requests[len(p.requests)-1].Prompt
}

// runPrompt runs one prompt with timeZone on a chat whose Claude session is
// sessionID, and returns the prompt the harness received.
func runPrompt(t *testing.T, timeZone, sessionID string) string {
	t.Helper()
	provider := &captureProvider{}
	store := newMemoryChats()
	sessions := chat.SessionIDs{}
	if sessionID != "" {
		sessions[chat.ProviderClaude] = sessionID
	}
	meta, err := store.Create(context.Background(), chat.Meta{
		ID:       "abcdef123456",
		Title:    "existing",
		Provider: provider.ID(),
		Model:    "claude-sonnet-4-5",
		Sessions: sessions,
		Cwd:      t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, service.NewHub(store), registry)
	handle, err := svc.Start(service.StartInput{
		ChatID: meta.ID, Prompt: "remind me at 9", Actor: service.Actor{Email: "alice@example.com"}, TimeZone: timeZone,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range handle.Done {
	}
	return provider.lastPrompt(t)
}

func TestFreshSessionCarriesTheSendersTimeZone(t *testing.T) {
	prompt := runPrompt(t, "Africa/Cairo", "")
	if !strings.HasPrefix(prompt, "User timezone: Africa/Cairo (UTC+02:00)") {
		t.Fatalf("prompt does not open with the sender's timezone: %q", prompt)
	}
	if !strings.Contains(prompt, "current local time") {
		t.Fatalf("prompt does not carry the local time: %q", prompt)
	}
	if !strings.HasSuffix(prompt, "remind me at 9") {
		t.Fatalf("prompt does not end with the user's request: %q", prompt)
	}
}

func TestContinuedSessionDoesNotRepeatTheTimeZone(t *testing.T) {
	if prompt := runPrompt(t, "Africa/Cairo", "claude-session-1"); prompt != "remind me at 9" {
		t.Fatalf("a continued session repeated the timezone: %q", prompt)
	}
}

func TestFreshSessionWithoutTimeZoneIsUnchanged(t *testing.T) {
	if prompt := runPrompt(t, "", ""); prompt != "remind me at 9" {
		t.Fatalf("prompt without a timezone changed: %q", prompt)
	}
}

func TestFreshSessionDropsAnUnknownTimeZone(t *testing.T) {
	if prompt := runPrompt(t, "Mars/Olympus", ""); prompt != "remind me at 9" {
		t.Fatalf("prompt with an unknown timezone changed: %q", prompt)
	}
}
