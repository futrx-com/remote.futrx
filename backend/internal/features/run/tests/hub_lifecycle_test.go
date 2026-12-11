package tests

import (
	"context"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

type versionedStore struct {
	version        string
	versionRead    chan struct{}
	releaseVersion chan struct{}
}

func (s *versionedStore) HistoryVersion(context.Context, chatservice.ID) (string, error) {
	version := s.version
	if s.versionRead != nil {
		close(s.versionRead)
		<-s.releaseVersion
	}
	return version, nil
}
func (s *versionedStore) ReadEvents(context.Context, chatservice.ID) ([]chatservice.Event, error) {
	return []chatservice.Event{{Seq: 1, Type: "user", Text: s.version}}, nil
}
func (s *versionedStore) ReadEventsAfter(ctx context.Context, id chatservice.ID, _ int64) ([]chatservice.Event, error) {
	return s.ReadEvents(ctx, id)
}
func (s *versionedStore) AppendEvent(_ context.Context, _ chatservice.ID, event chatservice.Event) (chatservice.Event, error) {
	return event, nil
}

func TestSubscribeKeepsHistoryVersionAndReplayOnSameBranch(t *testing.T) {
	store := &versionedStore{version: "old", versionRead: make(chan struct{}), releaseVersion: make(chan struct{})}
	hub := service.NewHub(store)
	subscribed := make(chan *service.Subscription, 1)
	go func() {
		sub, err := hub.Subscribe(context.Background(), "abcd")
		if err != nil {
			panic(err)
		}
		subscribed <- sub
	}()
	<-store.versionRead
	mutated := make(chan struct{})
	go func() {
		if err := hub.MutateIdle("abcd", func() error { store.version = "new"; close(mutated); return nil }); err != nil {
			panic(err)
		}
	}()
	select {
	case <-mutated:
		t.Fatal("rewind crossed subscription snapshot")
	case <-time.After(20 * time.Millisecond):
	}
	close(store.releaseVersion)
	sub := <-subscribed
	defer sub.Close()
	if event := receiveEvent(t, sub); event.Text != "old" {
		t.Fatalf("replay=%#v", event)
	}
	if event := receiveEvent(t, sub); event.HistoryVersion != "old" {
		t.Fatalf("version=%#v", event)
	}
	<-mutated
}

func TestIdleMutationBlocksNewRunUntilHistoryResetCompletes(t *testing.T) {
	hub := service.NewHub(nil)
	entered, release := make(chan struct{}), make(chan struct{})
	mutationDone := make(chan error, 1)
	go func() { mutationDone <- hub.MutateIdle("abcd", func() error { close(entered); <-release; return nil }) }()
	<-entered
	started := make(chan bool, 1)
	go func() { _, ok := hub.StartRun("abcd", func() {}); started <- ok }()
	select {
	case <-started:
		t.Fatal("run began during rewind")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := <-mutationDone; err != nil {
		t.Fatal(err)
	}
	if !<-started {
		t.Fatal("run failed after rewind")
	}
	if err := hub.MutateIdle("abcd", func() error { t.Fatal("mutated a running chat"); return nil }); err != chat.ErrChatRunning {
		t.Fatal(err)
	}
}

func TestSubscribeDuringHandoffCompaction(t *testing.T) {
	hub := service.NewHub(nil)
	id, _ := hub.StartRun("abcd", func() {})
	finish := hub.BeginHandoffCompaction("abcd", "codex", "claude")
	sub, err := hub.Subscribe(context.Background(), "abcd")
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	ev := receiveEvent(t, sub)
	if ev.Type != "sync" || !ev.Running || ev.Handoff == nil || ev.Handoff.From != "codex" || ev.Handoff.To != "claude" {
		t.Fatalf("snapshot during compaction: %+v", ev)
	}
	finish()
	if ev := receiveEvent(t, sub); ev.Type != "sync" || !ev.Running || ev.Handoff != nil {
		t.Fatalf("snapshot after compaction: %+v", ev)
	}
	hub.FinishRun("abcd", id)
	if ev := receiveEvent(t, sub); ev.Type != "sync" || ev.Running || ev.Handoff != nil {
		t.Fatalf("snapshot after run: %+v", ev)
	}
}
