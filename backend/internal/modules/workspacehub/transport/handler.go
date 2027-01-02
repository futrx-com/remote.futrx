// Package transport is the workspacehub module's WebSocket, which streams
// the caller's view of the workspace to the browser.
package transport

import (
	"net/http"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspacehub"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspacehub/service"
	"github.com/gorilla/websocket"
)

// Handler serves the workspace socket. It works out who is calling, opens the
// caller's feed from the service, and writes the snapshot and then each event
// the feed lets through, pinging the browser while the socket is idle. The
// browser sends nothing the server uses; reading only notices when it leaves.
type Handler struct {
	service *service.Service
}

// New returns a Handler for svc.
func New(svc *service.Service) *Handler {
	return &Handler{service: svc}
}

// RegisterRoutes mounts the workspace socket on mux. upgrader is the server's
// shared one, which keeps gorilla's same-origin check.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, upgrader websocket.Upgrader) {
	mux.HandleFunc(workspacehub.Route, func(w http.ResponseWriter, r *http.Request) {
		h.handle(upgrader, w, r)
	})
}

// handle answers 401 without a signed-in caller. Otherwise it upgrades the
// connection, opens the caller's feed, and streams it until either side
// leaves. If the snapshot cannot be read, it sends an error message instead
// and closes.
func (h *Handler) handle(upgrader websocket.Upgrader, w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(workspacehub.MaxMessageBytes)

	feed, err := h.service.Open(r.Context(), caller)
	if err != nil {
		_ = conn.WriteJSON(map[string]string{"type": workspacehub.MessageError, "message": err.Error()})
		return
	}
	defer feed.Close()
	if r.URL.Query().Get(workspacehub.NotificationsQuery) == "1" {
		feed.ReceiveNotifications()
	}

	done := make(chan struct{})
	go write(conn, feed, done)

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			close(done)
			return
		}
	}
}

// write sends the snapshot, then each live event the caller may see, and
// pings every workspacehub.PingInterval. It closes conn and returns when a
// write fails, the feed ends, or done is closed.
func write(conn *websocket.Conn, feed *service.Feed, done <-chan struct{}) {
	defer conn.Close()
	ticker := time.NewTicker(workspacehub.PingInterval)
	defer ticker.Stop()

	_ = conn.SetWriteDeadline(time.Now().Add(workspacehub.WriteTimeout))
	if err := conn.WriteJSON(feed.Snapshot()); err != nil {
		return
	}

	for {
		select {
		case ev, ok := <-feed.Events():
			if !ok {
				return
			}
			if ev, ok = feed.Visible(ev); !ok {
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(workspacehub.WriteTimeout))
			if err := conn.WriteJSON(ev); err != nil {
				return
			}
		case <-ticker.C:
			deadline := time.Now().Add(workspacehub.WriteTimeout)
			if err := conn.WriteControl(websocket.PingMessage, []byte(workspacehub.PingPayload), deadline); err != nil {
				return
			}
		case <-done:
			return
		}
	}
}
