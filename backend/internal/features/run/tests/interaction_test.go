package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type interactionResponseProvider struct {
	started  chan struct{}
	received chan harnessservice.InteractionResponse
}

func (*interactionResponseProvider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}

func (p *interactionResponseProvider) ID() harnessservice.ProviderID {
	return harnessservice.ProviderCodex
}

func (p *interactionResponseProvider) Capabilities(
	context.Context,
	harnessservice.CapabilityRequest,
) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{Provider: harnessservice.ProviderCodex}, nil
}

func (p *interactionResponseProvider) Run(
	ctx context.Context,
	req harnessservice.RunRequest,
	emit func(harnessservice.Event),
) error {
	close(p.started)
	select {
	case response := <-req.InteractionResponses:
		p.received <- response
	case <-ctx.Done():
		return ctx.Err()
	}
	emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
	return nil
}

func TestRespondInteractionRoutesAnswerToActiveRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	store := newMemoryChats()
	meta, err := store.Create(ctx, servicechat.Meta{
		ID:       "aabbccddeeff",
		Provider: servicechat.ProviderCodex,
		Cwd:      t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}

	provider := &interactionResponseProvider{
		started:  make(chan struct{}),
		received: make(chan harnessservice.InteractionResponse, 1),
	}
	registry := harnessservice.NewRegistry()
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

	want := harnessservice.InteractionResponse{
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
	meta, err := store.Create(context.Background(), servicechat.Meta{ID: "aabbccddeeff", Provider: servicechat.ProviderCodex})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	provider := &runtimeAgent{id: harnessservice.ProviderCodex, script: func(ctx context.Context, _ int, _ harnessservice.RunRequest, _ func(harnessservice.Event)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, nil, registry)
	answer := harnessservice.InteractionResponse{ID: "1", Result: json.RawMessage(`{}`)}
	if err := svc.RespondInteraction(meta.ID, answer); !errors.Is(err, run.ErrNoPendingInteraction) {
		t.Fatalf("idle chat: %v", err)
	}
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "ask me"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	for _, invalid := range []harnessservice.InteractionResponse{{Result: json.RawMessage(`{}`)}, {ID: " "}, {ID: "1"}} {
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
