package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
)

// memberWorkspace is a workspace with two projects, where the member belongs
// to proj1 only, and a chat in each project plus one outside any project.
func memberWorkspace() *workspace {
	w := newWorkspace(
		[]chat.Meta{testChat("chat1", "proj1"), testChat("chat_secret", "proj_secret"), testChat("loose_chat", "")},
		testProject("proj1"), testProject("proj_secret"),
	)
	w.projects.grant("proj1", member.Email)
	return w
}

func TestSnapshotForAdministratorHoldsEverything(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, admin)

	snapshot := feed.Snapshot()
	if snapshot.Type != workspacehub.MessageSnapshot {
		t.Fatalf("snapshot type = %q", snapshot.Type)
	}
	if !reflect.DeepEqual(snapshot.Chats, w.chats.chats) || !reflect.DeepEqual(snapshot.Projects, w.projects.projects) {
		t.Fatalf("snapshot = %+v, want every chat and project", snapshot)
	}
	if checks := w.projects.accessChecks(); len(checks) != 0 {
		t.Fatalf("an administrator's snapshot checked membership %d times, want none", len(checks))
	}
}

func TestSnapshotForMemberHoldsTheirProjectsAndLooseChats(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	snapshot := feed.Snapshot()
	if want := []project.Meta{testProject("proj1")}; !reflect.DeepEqual(snapshot.Projects, want) {
		t.Fatalf("projects = %+v, want %+v", snapshot.Projects, want)
	}
	if want := []chat.Meta{testChat("chat1", "proj1"), testChat("loose_chat", "")}; !reflect.DeepEqual(snapshot.Chats, want) {
		t.Fatalf("chats = %+v, want %+v", snapshot.Chats, want)
	}
	for _, check := range w.projects.accessChecks() {
		if check.email != member.Email {
			t.Fatalf("membership checked for %q, want %q", check.email, member.Email)
		}
	}
}

func TestSnapshotLeavesOutAProjectWhoseCheckFails(t *testing.T) {
	w := memberWorkspace()
	w.projects.fail("proj1")
	feed := w.open(t, member)

	snapshot := feed.Snapshot()
	if len(snapshot.Projects) != 0 {
		t.Fatalf("projects = %+v, want none", snapshot.Projects)
	}
	if want := []chat.Meta{testChat("loose_chat", "")}; !reflect.DeepEqual(snapshot.Chats, want) {
		t.Fatalf("chats = %+v, want only the loose chat", snapshot.Chats)
	}
}

func TestSnapshotForMemberIsEmptyNotNull(t *testing.T) {
	w := newWorkspace(nil)
	feed := w.open(t, member)

	if got := mustJSON(t, feed.Snapshot()); got != `{"type":"workspace.snapshot","chats":[],"projects":[]}` {
		t.Fatalf("snapshot JSON = %s", got)
	}
}

func TestOpenReportsAListingFailure(t *testing.T) {
	for name, breakIt := range map[string]func(*workspace){
		"chats":    func(w *workspace) { w.chats.err = errListFailed },
		"projects": func(w *workspace) { w.projects.listErr = errListFailed },
	} {
		t.Run(name, func(t *testing.T) {
			w := memberWorkspace()
			breakIt(w)
			feed, err := w.service.Open(context.Background(), member)
			if !errors.Is(err, errListFailed) || feed != nil {
				t.Fatalf("Open = %v, %v; want nil and the listing error", feed, err)
			}
		})
	}
}

func TestFeedReceivesEventsPublishedWhileTheSnapshotIsRead(t *testing.T) {
	w := memberWorkspace()
	// Publish from inside the listing: the feed must already be subscribed.
	w.service = service.New(w.hub, listThen(w.chats, func() { w.hub.PublishChatDelete("during") }), w.projects)
	feed := w.open(t, admin)

	if got := receive(t, feed.Events()); got.ID != "during" {
		t.Fatalf("event = %+v, want the chat.delete published during the snapshot", got)
	}
}

func TestFeedAdministratorSeesEveryEventUnchecked(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, admin)

	for _, ev := range []service.Event{
		{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj_secret"))},
		{Type: workspacehub.EventChatUpsert, Chat: ptr(testChat("chat_secret", "proj_secret"))},
		{Type: workspacehub.EventProjectUpsert},
		{Type: workspacehub.EventChatUpsert},
	} {
		got, ok := w.deliver(t, feed, ev)
		if !ok || !reflect.DeepEqual(got, ev) {
			t.Fatalf("Visible(%+v) = %+v, %t; want it unchanged", ev, got, ok)
		}
	}
	if checks := w.projects.accessChecks(); len(checks) != 0 {
		t.Fatalf("administrator events checked membership %d times, want none", len(checks))
	}
}

func TestFeedMemberReceivesUpsertOfProjectTheyBelongTo(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	ev := service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj1"))}
	got, ok := w.deliver(t, feed, ev)
	if !ok || got.Type != workspacehub.EventProjectUpsert {
		t.Fatalf("Visible = %+v, %t; want the project.upsert", got, ok)
	}
}

func TestFeedMemberAddedToProjectStartsSeeingItsChats(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)
	secretChat := service.Event{Type: workspacehub.EventChatUpsert, Chat: ptr(testChat("chat_secret", "proj_secret"))}

	if _, ok := w.deliver(t, feed, secretChat); ok {
		t.Fatal("chat in a project the member cannot reach was forwarded")
	}
	w.projects.grant("proj_secret", member.Email)
	if _, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj_secret"))}); !ok {
		t.Fatal("upsert of a project the member just joined was suppressed")
	}
	if _, ok := w.deliver(t, feed, secretChat); !ok {
		t.Fatal("chat in a project the member just joined was suppressed")
	}
}

func TestFeedMemberBlockedFromUpsertOfOtherProject(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	ev := service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj_secret"))}
	if got, ok := w.deliver(t, feed, ev); ok {
		t.Fatalf("Visible = %+v, want the upsert suppressed", got)
	}
}

func TestFeedMemberBlockedWhenTheCheckFails(t *testing.T) {
	w := newWorkspace(nil)
	w.projects.fail("proj_new")
	w.projects.grant("proj_new", member.Email)
	feed := w.open(t, member)

	ev := service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj_new"))}
	if got, ok := w.deliver(t, feed, ev); ok {
		t.Fatalf("Visible = %+v, want the upsert suppressed when the check fails", got)
	}
}

func TestFeedRevokedAccessSendsDelete(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	w.projects.revoke("proj1", member.Email)
	got, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj1"))})
	if want := (service.Event{Type: workspacehub.EventProjectDelete, ID: "proj1"}); !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("Visible = %+v, %t; want the synthetic %+v", got, ok, want)
	}
	// The project is gone from the member's set: its chats stop, and a second
	// upsert is suppressed instead of deleting again.
	if _, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventChatUpsert, Chat: ptr(testChat("chat1", "proj1"))}); ok {
		t.Fatal("chat in a revoked project was forwarded")
	}
	if _, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj1"))}); ok {
		t.Fatal("second upsert of a revoked project was forwarded")
	}
}

func TestFeedFailedCheckOfKnownProjectSendsDelete(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	w.projects.fail("proj1")
	got, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj1"))})
	if !ok || got.Type != workspacehub.EventProjectDelete || got.ID != "proj1" {
		t.Fatalf("Visible = %+v, %t; want a synthetic project.delete for proj1", got, ok)
	}
}

func TestFeedLiveCheckUsesItsOwnBoundedContext(t *testing.T) {
	w := memberWorkspace()
	ctx, cancel := context.WithCancel(context.Background())
	feed, err := w.service.Open(ctx, member)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer feed.Close()
	// The socket's request context can end long before the socket does.
	cancel()

	if _, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventProjectUpsert, Project: ptr(testProject("proj1"))}); !ok {
		t.Fatal("upsert was suppressed after the opening context ended")
	}
	checks := w.projects.accessChecks()
	last := checks[len(checks)-1]
	if last.id != "proj1" || last.email != member.Email || !last.hasDeadline || last.ctxErr != nil {
		t.Fatalf("live check = %+v, want a live context with a deadline", last)
	}
}

func TestFeedChatUpsertForReachableProject(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	got, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventChatUpsert, Chat: ptr(testChat("chat1", "proj1"))})
	if !ok || got.Type != workspacehub.EventChatUpsert {
		t.Fatalf("Visible = %+v, %t; want the chat.upsert", got, ok)
	}
}

func TestFeedChatUpsertBlockedForUnreachableProject(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	if got, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventChatUpsert, Chat: ptr(testChat("chat_secret", "proj_secret"))}); ok {
		t.Fatalf("Visible = %+v, want the chat.upsert suppressed", got)
	}
}

func TestFeedLooseChatAlwaysForwarded(t *testing.T) {
	w := newWorkspace(nil)
	feed := w.open(t, member)

	got, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventChatUpsert, Chat: ptr(testChat("loose_chat", ""))})
	if !ok || got.Type != workspacehub.EventChatUpsert {
		t.Fatalf("Visible = %+v, %t; want the loose chat forwarded", got, ok)
	}
}

func TestFeedProjectDeleteAlwaysForwardedAndForgetsTheProject(t *testing.T) {
	w := memberWorkspace()
	feed := w.open(t, member)

	for _, id := range []string{"proj1", "proj_secret"} {
		ev := service.Event{Type: workspacehub.EventProjectDelete, ID: id}
		if got, ok := w.deliver(t, feed, ev); !ok || !reflect.DeepEqual(got, ev) {
			t.Fatalf("Visible(%+v) = %+v, %t; want it forwarded", ev, got, ok)
		}
	}
	if _, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventChatUpsert, Chat: ptr(testChat("chat1", "proj1"))}); ok {
		t.Fatal("chat in a deleted project was forwarded")
	}
}

func TestFeedChatDeleteAlwaysForwarded(t *testing.T) {
	w := newWorkspace(nil)
	feed := w.open(t, member)

	ev := service.Event{Type: workspacehub.EventChatDelete, ID: "chat42"}
	if got, ok := w.deliver(t, feed, ev); !ok || !reflect.DeepEqual(got, ev) {
		t.Fatalf("Visible = %+v, %t; want the chat.delete forwarded", got, ok)
	}
}

func TestFeedNilProjectUpsertSuppressed(t *testing.T) {
	w := newWorkspace(nil)
	feed := w.open(t, member)

	if got, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventProjectUpsert}); ok {
		t.Fatalf("Visible = %+v, want a project.upsert without a project suppressed", got)
	}
}

func TestFeedNilChatUpsertSuppressed(t *testing.T) {
	w := newWorkspace(nil)
	feed := w.open(t, member)

	if got, ok := w.deliver(t, feed, service.Event{Type: workspacehub.EventChatUpsert}); ok {
		t.Fatalf("Visible = %+v, want a chat.upsert without a chat suppressed", got)
	}
}

func TestFeedUnknownEventTypeForwarded(t *testing.T) {
	w := newWorkspace(nil)
	feed := w.open(t, member)

	ev := service.Event{Type: "system.ping"}
	if got, ok := w.deliver(t, feed, ev); !ok || got.Type != "system.ping" {
		t.Fatalf("Visible = %+v, %t; want unknown event types forwarded", got, ok)
	}
}

func TestFeedCloseEndsItsEvents(t *testing.T) {
	w := newWorkspace(nil)
	feed, err := w.service.Open(context.Background(), coreaccess.Caller{Email: member.Email})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	feed.Close()
	w.hub.PublishChatDelete("c1")
	assertClosed(t, feed.Events())
}

// listedChats wraps a ChatLister to run a hook before listing.
type listedChats struct {
	chats  service.ChatLister
	before func()
}

func (l listedChats) List(ctx context.Context) ([]chat.Meta, error) {
	l.before()
	return l.chats.List(ctx)
}

func listThen(chats service.ChatLister, before func()) service.ChatLister {
	return listedChats{chats: chats, before: before}
}

func ptr[T any](value T) *T {
	return &value
}
