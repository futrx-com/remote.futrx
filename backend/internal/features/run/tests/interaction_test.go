package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

type interactionResponseProvider struct {
	started  chan struct{}
	received chan harness.InteractionResponse
}

func (*interactionResponseProvider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harness.PromptWithHistory(history, prompt)
}

func (p *interactionResponseProvider) ID() harness.ProviderID { return harness.ProviderCodex }

func (p *interactionResponseProvider) Capabilities(
	context.Context,
	harness.CapabilityRequest,
) (harness.Capabilities, error) {
	return harness.Capabilities{Provider: harness.ProviderCodex}, nil
}

func (p *interactionResponseProvider) Run(
	ctx context.Context,
	req harness.RunRequest,
	emit func(harness.Event),
) error {
	close(p.started)
	select {
	case response := <-req.InteractionResponses:
		p.received <- response
	case <-ctx.Done():
		return ctx.Err()
	}
	emit(harness.Event{Type: harness.EventRunCompleted})
	return nil
}

func TestRespondInteractionRoutesAnswerToActiveRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	store := newMemoryChats()
	meta, err := store.Create(ctx, chatservice.Meta{
		ID:       "aabbccddeeff",
		Provider: chat.ProviderCodex,
		Cwd:      t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}

	provider := &interactionResponseProvider{
		started:  make(chan struct{}),
		received: make(chan harness.InteractionResponse, 1),
	}
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, service.NewHub(store), registry)
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "continue"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-provider.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	want := harness.InteractionResponse{
		ID:     `"request-42"`,
		Result: json.RawMessage(`{"decision":"accept"}`),
	}
	if err := svc.RespondInteraction(meta.ID, want); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-provider.received:
		if got.ID != want.ID || string(got.Result) != string(want.Result) || len(got.Error) != 0 {
			t.Fatalf("response = %#v, want %#v", got, want)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	select {
	case result := <-handle.Done:
		if result.Err != nil {
			t.Fatal(result.Err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestRespondInteractionRefusesAnswersNoRunCanTake(t *testing.T) {
	store := newMemoryChats()
	meta, err := store.Create(context.Background(), chatservice.Meta{ID: "aabbccddeeff", Provider: chat.ProviderCodex})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	provider := &runtimeAgent{id: harness.ProviderCodex, script: func(ctx context.Context, _ int, _ harness.RunRequest, _ func(harness.Event)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, nil, registry)
	answer := harness.InteractionResponse{ID: "1", Result: json.RawMessage(`{}`)}
	if err := svc.RespondInteraction(meta.ID, answer); !errors.Is(err, run.ErrNoPendingInteraction) {
		t.Fatalf("idle chat: %v", err)
	}
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "ask me"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	for _, invalid := range []harness.InteractionResponse{{Result: json.RawMessage(`{}`)}, {ID: " "}, {ID: "1"}} {
		if err := svc.RespondInteraction(meta.ID, invalid); !errors.Is(err, run.ErrNoPendingInteraction) {
			t.Fatalf("invalid answer %+v: %v", invalid, err)
		}
	}
	for range configconstants.PromptInteractionResponseQueueCapacity {
		if err := svc.RespondInteraction(meta.ID, answer); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.RespondInteraction(meta.ID, answer); !errors.Is(err, run.ErrInteractionQueueFull) {
		t.Fatalf("full queue: %v", err)
	}
	svc.CancelPrompt(context.Background(), meta.ID)
	awaitIdle(t, handle)
	if err := svc.RespondInteraction(meta.ID, answer); !errors.Is(err, run.ErrNoPendingInteraction) {
		t.Fatalf("finished run: %v", err)
	}
}
