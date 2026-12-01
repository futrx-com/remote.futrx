// Package api implements the Browser application's host API. The drawer talks
// to the browser service in the project container over a WebSocket that Remote
// relays (the manifest's `socket` declaration), and Remote's own session and
// project-membership checks guard that route. The service cannot see who the
// caller is, so before connecting the drawer asks this backend for a ticket: a
// short-lived value signed with the install's access token, which the service
// verifies. A container on the shared bridge that lacks the token cannot make
// one. The executable composition root lives at backend/main.go.
package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

const (
	// tokenKey is the install-time input the service and this backend share.
	tokenKey = applications.BrowserAccessTokenKey
	// ticketLifetime is how long a ticket may be used to open a connection.
	ticketLifetime = 60 * time.Second
)

type api struct {
	router *applications.Router
	now    func() time.Time

	mu    sync.RWMutex
	token string
}

var _ applications.Backend = (*api)(nil)

// New returns the backend.
func New() applications.Backend {
	return newAPI(time.Now)
}

func newAPI(now func() time.Time) *api {
	a := &api{router: applications.NewRouter(), now: now}
	a.router.GET("ticket", "Mint a one-use ticket for the live-view WebSocket", a.ticket)
	return a
}

func (a *api) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{APIVersion: applications.APIVersion, Routes: a.router.Routes()}, nil
}

// Init learns the install's access token.
func (a *api) Init(instance applications.Instance) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.token = instance.Env[tokenKey]
	return nil
}

func (a *api) Handle(request applications.Request) (applications.Response, error) {
	return a.router.Serve(request), nil
}

// signTicket binds the random nonce to the expiry so each connection can
// consume a separate ticket, even when two viewers connect at the same time.
func signTicket(token string, expires time.Time, nonce, viewerID string) string {
	claims := strconv.FormatInt(expires.UnixMilli(), 10) + "." + nonce + "." + viewerID
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("ws:" + claims))
	return claims + "." + hex.EncodeToString(mac.Sum(nil))
}

func (a *api) ticket(request applications.Request) applications.Response {
	a.mu.RLock()
	token := a.token
	a.mu.RUnlock()
	if token == "" {
		return applications.Errorf(http.StatusConflict,
			"this install has no access token; stop and start the Browser application, or reinstall it, to update it")
	}
	device := request.Query["device"]
	if len(device) != 1 {
		return applications.Errorf(http.StatusBadRequest, "Browser requires a valid device ID")
	}
	viewerID := applications.BrowserViewerID(token, request.Caller.Email, device[0])
	if viewerID == "" {
		return applications.Errorf(http.StatusBadRequest, "Browser requires a valid device ID")
	}
	response := applications.JSON(http.StatusOK, map[string]string{
		"ticket":   signTicket(token, a.now().Add(ticketLifetime), rand.Text(), viewerID),
		"viewerId": viewerID,
		"context":  viewerID, // Older drawers read this field.
	})
	response.Headers["Cache-Control"] = []string{"no-store"}
	return response
}
