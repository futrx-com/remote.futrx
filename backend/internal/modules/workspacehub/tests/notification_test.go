package tests

import (
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspacehub/service"
)

func TestNotificationsReachOnlyTheSubscribersThatAskedForThem(t *testing.T) {
	hub := service.NewHub()
	feeds := service.New(hub, &fakeChats{}, &fakeProjects{})
	open := func(email string, alerts bool) *service.Feed {
		feed, err := feeds.Open(t.Context(), coreaccess.Caller{Email: email})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(feed.Close)
		if alerts {
			feed.ReceiveNotifications()
		}
		return feed
	}
	desktop := open("Member@example.com", true)
	browser := open("member@example.com", false)
	other := open("other@example.com", true)

	alert := service.Notification{Title: "Done"}
	if !hub.PublishNotification("member@example.com", alert) {
		t.Fatal("no subscriber took the notification")
	}
	if hub.PublishNotification("nobody@example.com", alert) {
		t.Fatal("a notification for nobody was delivered")
	}
	ev, ok := desktop.Visible(<-desktop.Events())
	if !ok || ev.Type != "notification" || ev.Notification.Title != "Done" {
		t.Fatalf("desktop received %+v", ev)
	}
	if len(browser.Events()) != 0 || len(other.Events()) != 0 {
		t.Fatal("the notification reached someone else")
	}
}
