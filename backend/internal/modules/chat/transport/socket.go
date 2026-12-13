package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/gorilla/websocket"
)

// Socket serves the chat socket: after checking the caller may see the
// chat, it streams the chat's events and its run's transient messages, and
// passes the browser's prompts, cancels, and answers to the chat's run.
type Socket struct {
	config SocketConfig
	chats  *service.Service
	access *service.AccessService
	live   *service.Live
}

// SocketConfig says how the server authenticates and how a run started from
// the socket is attributed.
type SocketConfig struct {
	// AuthenticationDisabled is set when the server runs without the auth
	// service: every caller is treated as an administrator and no project
	// membership is checked.
	AuthenticationDisabled bool
	// RunContext returns the context the socket's runs start from, carrying
	// the audit caller of the request that opened it with email and isAdmin
	// as the actor. A run outlives that request.
	RunContext func(r *http.Request, email string, isAdmin bool) context.Context
}

// socketMessage is a message the browser sends: a prompt, a cancel, or the
// answer to an agent's question.
type socketMessage struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ClientID string `json:"clientId,omitempty"`
	// TimeZone is the sender's IANA timezone, read from their browser. It
	// describes the sender, not the workspace: several people can share a
	// project from different zones.
	TimeZone      string          `json:"timeZone,omitempty"`
	InteractionID string          `json:"interactionId,omitempty"`
	Result        json.RawMessage `json:"result,omitempty"`
	Error         json.RawMessage `json:"error,omitempty"`
}

// NewSocket returns a Socket over chats, the callers' view of them, and their
// live runs.
func NewSocket(chats *service.Service, access *service.AccessService, live *service.Live, config SocketConfig) *Socket {
	return &Socket{config: config, chats: chats, access: access, live: live}
}

// RegisterRoutes mounts the chat socket on mux. upgrader is the server's
// shared one.
func (s *Socket) RegisterRoutes(mux *http.ServeMux, upgrader websocket.Upgrader) {
	mux.HandleFunc(chat.SocketRoute, func(w http.ResponseWriter, r *http.Request) {
		s.handle(upgrader, w, r)
	})
}

// handle answers 400 for an invalid chat ID, 404 for a missing chat, 401
// without a caller, and 403 when the chat is in a project the caller is not
// a member of; administrators reach every project. Otherwise it upgrades the
// connection, streams the chat after the since query parameter, and handles
// the browser's messages until either side leaves.
func (s *Socket) handle(upgrader websocket.Upgrader, w http.ResponseWriter, r *http.Request) {
	id := chat.ID(strings.TrimPrefix(r.URL.Path, chat.SocketRoute))
	if !chat.ValidID(id) {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}
	meta, err := s.chats.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, chat.ErrNotFound) || os.IsNotExist(err) {
			http.Error(w, "chat not found", http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	email, isAdmin := "", true
	if !s.config.AuthenticationDisabled {
		caller, ok := coretransport.CallerFrom(r.Context())
		if !ok || caller.Email == "" {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		email, isAdmin = caller.Email, caller.IsAdmin
		if meta.ProjectID != "" && !isAdmin {
			member, err := s.access.HasProjectAccess(r.Context(), meta.ProjectID, email)
			if err != nil {
				http.Error(w, "access check failed", http.StatusInternalServerError)
				return
			}
			if !member {
				http.Error(w, "not a member of this project", http.StatusForbidden)
				return
			}
		}
	}

	// An agent run outlives the HTTP request that started it, so the run
	// context is rooted in Background. It still carries the audit caller so
	// the service layer can attribute the run to this session.
	runCtx := s.config.RunContext(r, email, isAdmin)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(chat.SocketMaxMessageBytes)

	feed, err := s.live.Follow(r.Context(), id, sinceSeq(r))
	if err != nil {
		_ = conn.Close()
		return
	}
	defer feed.Close()

	go write(conn, feed)

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg socketMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "prompt":
			err := s.live.Prompt(service.PromptInput{
				ChatID:        id,
				Prompt:        msg.Text,
				TimeZone:      normalizeTimeZone(msg.TimeZone),
				Email:         email,
				IsAdmin:       isAdmin,
				ParentContext: runCtx,
			}, feed.SendTransient)
			if msg.ClientID != "" {
				feed.SendTransient(service.PromptAckEvent(msg.ClientID, err == nil))
			}
		case "cancel":
			if !s.live.Cancel(runCtx, id) {
				feed.SendTransient(service.ErrorEvent("no prompt is currently running"))
			}
		case "interaction_response":
			if err := s.live.Respond(id, msg.InteractionID, msg.Result, msg.Error); err != nil {
				feed.SendTransient(service.ErrorEvent(err.Error()))
			}
		}
	}
}

// write sends each of feed's events and pings every
// chat.SocketPingInterval. It closes conn and returns when a write fails or
// the feed ends.
func write(conn *websocket.Conn, feed service.Feed) {
	ticker := time.NewTicker(chat.SocketPingInterval)
	defer ticker.Stop()
	defer conn.Close()

	for {
		select {
		case ev, ok := <-feed.Events():
			if !ok {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(chat.SocketWriteTimeout))
			if err := conn.WriteJSON(ev); err != nil {
				return
			}
		case <-ticker.C:
			deadline := time.Now().Add(chat.SocketWriteTimeout)
			if err := conn.WriteControl(websocket.PingMessage, []byte("ping"), deadline); err != nil {
				return
			}
		}
	}
}

// sinceSeq returns the since query parameter, the sequence the browser has
// already seen, or zero when it is missing or invalid.
func sinceSeq(r *http.Request) int64 {
	raw := strings.TrimSpace(r.URL.Query().Get("since"))
	if raw == "" {
		return 0
	}
	seq, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seq < 0 {
		return 0
	}
	return seq
}

// normalizeTimeZone returns the IANA name raw resolves to, or "" when it is
// not one this host knows. A browser sends its own zone with each prompt; any
// other value is dropped rather than carried into the agent's context.
func normalizeTimeZone(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 64 {
		return ""
	}
	location, err := time.LoadLocation(raw)
	if err != nil {
		return ""
	}
	return location.String()
}
