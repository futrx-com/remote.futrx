package tests

import (
	"encoding/json"
	"sync"
	"testing"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
)

func TestHubPublishesEachEventKindToEverySubscriber(t *testing.T) {
	hub := service.NewHub()
	first, second := hub.Subscribe(), hub.Subscribe()
	defer first.Close()
	defer second.Close()

	hub.PublishChatUpsert(chat("c1", "p1"))
	hub.PublishChatDelete("c2")
	hub.PublishProjectUpsert(project("p1"))
	hub.PublishProjectDelete("p2")

	// The JSON is what the socket sends, so its shape is part of the API.
	want := []string{
		`{"type":"chat.upsert","chat":` + mustJSON(t, chat("c1", "p1")) + `}`,
		`{"type":"chat.delete","id":"c2"}`,
		`{"type":"project.upsert","project":` + mustJSON(t, project("p1")) + `}`,
		`{"type":"project.delete","id":"p2"}`,
	}
	for name, sub := range map[string]*service.Subscription{"first": first, "second": second} {
		for i, wantJSON := range want {
			if got := mustJSON(t, receive(t, sub.Events())); got != wantJSON {
				t.Fatalf("%s subscriber event %d = %s, want %s", name, i, got, wantJSON)
			}
		}
	}
}

func TestHubUpsertsCarryACopyOfTheMeta(t *testing.T) {
	hub := service.NewHub()
	sub := hub.Subscribe()
	defer sub.Close()

	meta := chat("c1", "")
	hub.PublishChatUpsert(meta)
	meta.Title = "changed after publishing"
	if got := receive(t, sub.Events()); got.Chat.Title != "Chat c1" {
		t.Fatalf("published chat title = %q, want the value at publish time", got.Chat.Title)
	}
}

func TestHubSubscriberSeesOnlyEventsAfterSubscribing(t *testing.T) {
	hub := service.NewHub()
	hub.PublishChatDelete("before")
	sub := hub.Subscribe()
	defer sub.Close()
	hub.PublishChatDelete("after")

	if got := receive(t, sub.Events()); got.ID != "after" {
		t.Fatalf("first event id = %q, want after", got.ID)
	}
}

func TestHubUnsubscribedSubscriberGetsNothingMore(t *testing.T) {
	hub := service.NewHub()
	leaving, staying := hub.Subscribe(), hub.Subscribe()
	defer staying.Close()

	leaving.Close()
	hub.PublishChatDelete("c1")

	if _, ok := <-leaving.Events(); ok {
		t.Fatal("a closed subscription must have a closed channel")
	}
	if got := receive(t, staying.Events()); got.ID != "c1" {
		t.Fatalf("remaining subscriber got %+v, want chat.delete c1", got)
	}
	// Closing again is harmless.
	leaving.Close()
}

func TestHubDropsASubscriberThatFillsItsBuffer(t *testing.T) {
	hub := service.NewHub()
	slow, keepingUp := hub.Subscribe(), hub.Subscribe()
	defer keepingUp.Close()

	for i := 0; i <= workspacehub.SubscriptionBuffer; i++ {
		hub.PublishChatDelete(chatservice.ID("c"))
		if i < workspacehub.SubscriptionBuffer {
			receive(t, keepingUp.Events())
		}
	}

	// The slow subscriber keeps what was buffered, then sees its channel close.
	drained := 0
	for range slow.Events() {
		drained++
	}
	if drained != workspacehub.SubscriptionBuffer {
		t.Fatalf("slow subscriber drained %d events, want %d", drained, workspacehub.SubscriptionBuffer)
	}
	// The overflowing event still reached the subscriber that kept up.
	receive(t, keepingUp.Events())

	// Once dropped, it gets nothing more, and closing it is still safe.
	hub.PublishProjectDelete("p1")
	slow.Close()
	if got := receive(t, keepingUp.Events()); got.Type != workspacehub.EventProjectDelete {
		t.Fatalf("event after the drop = %+v, want project.delete", got)
	}
}

func TestHubPublishesConcurrentlyWithSubscribing(t *testing.T) {
	hub := service.NewHub()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			sub := hub.Subscribe()
			hub.PublishProjectUpsert(projectservice.Meta{ID: "p1"})
			sub.Close()
		}()
		go func() {
			defer wg.Done()
			hub.PublishChatDelete("c1")
		}()
	}
	wg.Wait()
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %T: %v", value, err)
	}
	return string(raw)
}
