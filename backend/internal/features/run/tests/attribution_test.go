package tests

import (
	"context"
	"testing"

	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

func TestPromptEventsPersistInitiatingUserForSuccessfulAndFailedRuns(t *testing.T) {
	for _, fail := range []bool{false, true} {
		provider := &usageProvider{fail: fail}
		svc, store, meta := newUsagePromptService(t, provider, &recordingLedger{})
		for _, email := range []string{"alice@example.com", "bob@example.com"} {
			handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "hello", Actor: service.Actor{Email: email}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			for range handle.Done {
			}
		}
		events, err := store.ReadEvents(context.Background(), meta.ID)
		if err != nil {
			t.Fatal(err)
		}
		var actor string
		var users, terminal int
		for _, event := range events {
			if event.Type == "user" {
				users++
				if users == 1 {
					actor = "alice@example.com"
				} else {
					actor = "bob@example.com"
				}
			}
			if event.UserEmail != actor || event.TurnID == "" {
				t.Fatalf("unattributed run event: %#v", event)
			}
			if event.Type == "complete" || event.Type == "error" {
				terminal++
			}
		}
		if users != 2 || terminal < 2 {
			t.Fatalf("missing run events: %#v", events)
		}
	}
}

func TestScheduledPromptUsesStoredOwnerAttribution(t *testing.T) {
	svc, store, meta := newUsagePromptService(t, &usageProvider{}, &recordingLedger{}, service.WithApplicationToolIssuer(stubApplicationTools{}))
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "scheduled", Actor: service.Actor{Email: "owner@example.com"}, ApplicationInstanceID: "task", ApplicationID: "example-app"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range handle.Done {
	}
	events, err := store.ReadEvents(context.Background(), meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("no events")
	}
	for _, event := range events {
		if event.UserEmail != "owner@example.com" || event.ApplicationID != "example-app" {
			t.Fatalf("lost scheduled attribution: %#v", event)
		}
	}
}
