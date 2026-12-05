package wstransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/service/audit"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
	serviceprompt "github.com/futrx-com/remote.futrx.com/internal/service/prompt"
	"github.com/futrx-com/remote.futrx.com/internal/service/runhub"
	"github.com/gorilla/websocket"
)

type ChatLookup interface {
	Get(ctx context.Context, id servicechat.ID) (servicechat.Meta, error)
}

type PromptRunner interface {
	Start(serviceprompt.StartInput, func(servicechat.Event)) (serviceprompt.RunHandle, error)
	CancelPrompt(ctx context.Context, id servicechat.ID) bool
	RespondInteraction(id servicechat.ID, response harness.InteractionResponse) error
}

// ProjectAccessChecker is the subset of the auth gate the chat WS needs:
// resolve the caller from the request and verify they can reach a project.
// Implemented by a small adapter wired up in transport.go.
type ProjectAccessChecker interface {
	CallerAndAdmin(ctx context.Context, r *http.Request) (string, bool, error)
	HasAccess(ctx context.Context, projectID serviceproject.ID, email string) (bool, error)
}

// Recheck deferred actions against current account and project permissions,
// rather than retaining the authenticated WebSocket's admin snapshot.
type QueuedPromptAccessChecker interface {
	QueuedPromptActor(context.Context, servicechat.ID, string) (serviceprompt.Actor, error)
}

type ChatSocket struct {
	chats  ChatLookup
	hub    *runhub.Hub
	runner PromptRunner
	access ProjectAccessChecker
	queue  *serviceprompt.Queue
}

func NewChatSocket(chats ChatLookup, hub *runhub.Hub, runner PromptRunner) *ChatSocket {
	s := &ChatSocket{chats: chats, hub: hub, runner: runner}
	// Route-composition tests can build the handler without live services.
	if hub == nil {
		return s
	}
	s.queue = serviceprompt.NewQueue(hub.IsRunning, s.startQueuedPrompt, func(id servicechat.ID) {
		hub.BroadcastTransient(id, servicechat.Event{Type: "system", Subtype: "prompt_queue_changed"})
	})
	hub.SetFinishedSubscriber(s.queue.RunFinished)
	return s
}

// WithAccessChecker turns on per-chat project-membership gating.
func (s *ChatSocket) WithAccessChecker(access ProjectAccessChecker) *ChatSocket {
	s.access = access
	return s
}

func (s *ChatSocket) queuedActor(ctx context.Context, id servicechat.ID, email string) (serviceprompt.Actor, error) {
	if s.access == nil {
		_, err := s.chats.Get(ctx, id)
		return serviceprompt.Actor{Email: email, IsAdmin: true}, err
	}
	if access, ok := s.access.(QueuedPromptAccessChecker); ok {
		return access.QueuedPromptActor(ctx, id, email)
	}
	return serviceprompt.Actor{}, errors.New("queued prompts require an account access checker")
}

func (s *ChatSocket) startQueuedPrompt(input serviceprompt.StartInput) (serviceprompt.RunHandle, error) {
	ctx, cancel := context.WithTimeout(input.ParentContext, 10*time.Second)
	defer cancel()
	actor, err := s.queuedActor(ctx, input.ChatID, input.Actor.Email)
	if err != nil {
		return serviceprompt.RunHandle{}, err
	}
	caller, _ := serviceaudit.CallerFrom(input.ParentContext)
	caller.Actor.IsAdmin = actor.IsAdmin
	input.ParentContext = serviceaudit.WithCaller(input.ParentContext, caller)
	input.Actor = actor
	return s.runner.Start(input, nil)
}

func (s *ChatSocket) PromptQueue() *serviceprompt.Queue { return s.queue }

func (s *ChatSocket) Handle(upgrader websocket.Upgrader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.handle(upgrader, w, r)
	}
}

func (s *ChatSocket) RegisterRoutes(mux *http.ServeMux, upgrader websocket.Upgrader) {
	mux.HandleFunc("/ws/chat/", s.Handle(upgrader))
}

func (s *ChatSocket) handle(upgrader websocket.Upgrader, w http.ResponseWriter, r *http.Request) {
	id := servicechat.ID(strings.TrimPrefix(r.URL.Path, "/ws/chat/"))
	if !servicechat.ValidID(id) {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}
	meta, err := s.chats.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, servicechat.ErrNotFound) || os.IsNotExist(err) {
			http.Error(w, "chat not found", http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	email, isAdmin := "", true
	if s.access != nil {
		email, isAdmin, err = s.access.CallerAndAdmin(r.Context(), r)
		if err != nil || email == "" {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		if meta.ProjectID != "" && !isAdmin {
			ok, err := s.access.HasAccess(r.Context(), serviceproject.ID(meta.ProjectID), email)
			if err != nil {
				http.Error(w, "access check failed", http.StatusInternalServerError)
				return
			}
			if !ok {
				http.Error(w, "not a member of this project", http.StatusForbidden)
				return
			}
		}
	}

	// An agent run outlives the HTTP request that started it, so the run
	// context is rooted in Background. It still carries the audit caller so
	// the service layer can attribute the run to this session.
	runCtx := serviceaudit.WithCaller(context.Background(), auditCaller(r, email, isAdmin))

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(1 << 20)

	sub, err := s.hub.SubscribeAfter(r.Context(), id, sinceSeq(r))
	if err != nil {
		_ = conn.Close()
		return
	}
	defer sub.Close()

	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		defer conn.Close()

		for {
			select {
			case ev, ok := <-sub.Events():
				if !ok {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
				queueChanged := ev.Type == "system" && ev.Subtype == "prompt_queue_changed"
				if !queueChanged {
					if err := conn.WriteJSON(ev); err != nil {
						return
					}
				}
				if queueChanged || ev.Type == "sync" {
					if _, err := s.queuedActor(r.Context(), id, email); err != nil {
						continue
					}
					if err := conn.WriteJSON(promptQueueEvent(s.queue.Snapshot(id, email))); err != nil {
						return
					}
				}
			case <-ticker.C:
				deadline := time.Now().Add(15 * time.Second)
				if err := conn.WriteControl(websocket.PingMessage, []byte("ping"), deadline); err != nil {
					return
				}
			}
		}
	}()

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg struct {
			Type          string          `json:"type"`
			Text          string          `json:"text,omitempty"`
			ClientID      string          `json:"clientId,omitempty"`
			InteractionID string          `json:"interactionId,omitempty"`
			Result        json.RawMessage `json:"result,omitempty"`
			Error         json.RawMessage `json:"error,omitempty"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "prompt":
			_, err := s.runner.Start(serviceprompt.StartInput{
				ChatID: id,
				Prompt: msg.Text,
				Actor: serviceprompt.Actor{
					Email:   email,
					IsAdmin: isAdmin,
				},
				ParentContext: runCtx,
			}, sub.SendTransient)
			if msg.ClientID != "" {
				sub.SendTransient(promptAckEvent(msg.ClientID, err == nil))
			}
		case "queue_prompt", "remove_queued_prompt", "resume_prompt_queue":
			if s.access != nil {
				current, _, err := s.access.CallerAndAdmin(r.Context(), r)
				if err != nil || current != email {
					if msg.Type == "queue_prompt" {
						sub.SendTransient(queuedPromptAck(msg.ClientID, false))
					}
					continue
				}
			}
			actor, err := s.queuedActor(r.Context(), id, email)
			if err != nil {
				if msg.Type == "queue_prompt" {
					sub.SendTransient(queuedPromptAck(msg.ClientID, false))
				}
				continue
			}
			switch msg.Type {
			case "queue_prompt":
				input := serviceprompt.StartInput{ChatID: id, Prompt: msg.Text, Actor: actor, ParentContext: runCtx}
				err := s.queue.Add(msg.ClientID, input)
				sub.SendTransient(queuedPromptAck(msg.ClientID, err == nil))
			case "remove_queued_prompt":
				s.queue.Remove(id, actor.Email, msg.ClientID)
			case "resume_prompt_queue":
				s.queue.Resume(id, actor.Email)
			}
		case "cancel":
			var cancelled bool
			_ = s.hub.MutateLifecycle(id, func() error {
				s.queue.Pause(id)
				cancelled = s.runner.CancelPrompt(runCtx, id)
				return nil
			})
			if !cancelled {
				sub.SendTransient(servicechat.Event{
					T:       time.Now().UnixMilli(),
					Type:    "error",
					Message: "no prompt is currently running",
				})
			}
		case "interaction_response":
			err := s.runner.RespondInteraction(id, harness.InteractionResponse{
				ID: msg.InteractionID, Result: msg.Result, Error: msg.Error,
			})
			if err != nil {
				sub.SendTransient(servicechat.Event{
					T: time.Now().UnixMilli(), Type: "error", Message: err.Error(),
				})
			}
		}
	}
}

// promptAckEvent tells the sending client what happened to its prompt, so a
// queued message is only dropped client-side once a run has actually accepted
// it. Connection-scoped and transient — never persisted or broadcast.
func promptAckEvent(clientID string, accepted bool) servicechat.Event {
	subtype := "prompt_rejected"
	if accepted {
		subtype = "prompt_accepted"
	}
	data, _ := json.Marshal(map[string]string{"clientId": clientID})
	return servicechat.Event{
		T:       time.Now().UnixMilli(),
		Type:    "system",
		Subtype: subtype,
		Data:    data,
	}
}

func promptQueueEvent(snapshot serviceprompt.QueueSnapshot) servicechat.Event {
	data, _ := json.Marshal(snapshot)
	return servicechat.Event{Type: "system", Subtype: "prompt_queue", Data: data}
}

func queuedPromptAck(id string, accepted bool) servicechat.Event {
	event := promptAckEvent(id, accepted)
	event.Subtype = "queue_" + event.Subtype
	return event
}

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
