package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func backendWithToken(t *testing.T, token string, now time.Time) *api {
	t.Helper()
	a := newAPI(func() time.Time { return now })
	if err := a.Init(applications.Instance{ContainerName: "project", Env: map[string]string{tokenKey: token}}); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestTicketRouteReturnsDistinctShortLivedTickets(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	api := backendWithToken(t, "secret-token", now)
	request := applications.Request{
		Method: "GET", Path: "ticket",
		Caller: applications.Caller{Email: "viewer@example.com"},
		Query:  map[string][]string{"device": {"9f821c91-9bb0-4c6d-be77-c60e3f89591e"}},
	}
	ticket := func() string {
		t.Helper()
		response, err := api.Handle(request)
		if err != nil || response.Status != http.StatusOK {
			t.Fatalf("response = %d, %v", response.Status, err)
		}
		var body struct{ Ticket, Context string }
		if err := json.Unmarshal(response.Body, &body); err != nil {
			t.Fatal(err)
		}
		parts := strings.Split(body.Ticket, ".")
		if len(parts) != 4 || parts[1] == "" || len(body.Context) != 64 || parts[2] != body.Context || body.Ticket != signTicket("secret-token", now.Add(time.Minute), parts[1], body.Context) {
			t.Fatal("invalid ticket")
		}
		if response.Headers["Cache-Control"][0] != "no-store" {
			t.Fatal("ticket responses must not be cached")
		}
		return body.Ticket
	}
	first, second := ticket(), ticket()
	if first == second {
		t.Fatal("two requests issued at the same time shared a ticket")
	}
	viewerID := func(ticket string) string { return strings.Split(ticket, ".")[2] }
	if viewerID(first) != viewerID(second) {
		t.Fatal("reconnecting the same user and device changed viewer IDs")
	}
	request.Caller.Email = "second@example.com"
	otherUser := ticket()
	if viewerID(otherUser) == viewerID(first) {
		t.Fatal("two users on the same device shared a viewer ID")
	}
	request.Query["device"][0] = "a033d3d2-892d-47b3-a395-f37442d6e38a"
	if viewerID(ticket()) == viewerID(otherUser) {
		t.Fatal("two devices for the same user shared a viewer ID")
	}
}

func TestWithoutATokenNoTicketIsIssued(t *testing.T) {
	response, _ := backendWithToken(t, "", time.Now()).Handle(applications.Request{Method: "GET", Path: "ticket"})
	if response.Status != http.StatusConflict || !strings.Contains(string(response.Body), "no access token") {
		t.Fatalf("response = %d %s", response.Status, response.Body)
	}
}

func TestOtherRoutesAreNotServed(t *testing.T) {
	for _, path := range []string{"tabs", "session", "action", "ports"} {
		response, _ := backendWithToken(t, "t", time.Now()).Handle(applications.Request{Method: "GET", Path: path})
		if response.Status != http.StatusNotFound {
			t.Errorf("%s -> %d, want 404", path, response.Status)
		}
	}
}

func TestTicketRequiresDeviceID(t *testing.T) {
	response, _ := backendWithToken(t, "secret-token", time.Now()).Handle(applications.Request{
		Method: "GET", Path: "ticket",
	})
	if response.Status != http.StatusBadRequest {
		t.Fatalf("response = %d %s", response.Status, response.Body)
	}
}
