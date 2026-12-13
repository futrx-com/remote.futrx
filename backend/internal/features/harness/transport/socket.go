package transport

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/gorilla/websocket"
)

// Socket streams every provider's sign-in state over WebSocket without
// depending on any concrete provider package: the raw status at
// /ws/<provider>/auth-status, for account managers, and the provider-neutral
// snapshot at /ws/agent-auth/<provider>, filtered to what the caller may see.
type Socket struct {
	accountAccess *accountaccess.Service
	bindings      []auth.Binding
}

// NewSocket returns a Socket over bindings, filtering accounts through
// accountAccess. Without accountAccess every caller sees every account and
// the raw status.
func NewSocket(bindings []auth.Binding, accountAccess *accountaccess.Service) *Socket {
	return &Socket{accountAccess: accountAccess, bindings: append([]auth.Binding(nil), bindings...)}
}

// RegisterRoutes mounts each binding's status streams on mux.
func (s *Socket) RegisterRoutes(mux *http.ServeMux, upgrader websocket.Upgrader) {
	for _, binding := range s.bindings {
		mux.HandleFunc("/ws/"+string(binding.ID())+"/auth-status", s.handle(binding, upgrader))
		if binding.Available() {
			mux.HandleFunc("/ws/agent-auth/"+string(binding.ID()), s.handleSnapshot(binding, upgrader))
		}
	}
}

// handleSnapshot streams binding's provider-neutral snapshot.
func (s *Socket) handleSnapshot(binding auth.Binding, upgrader websocket.Upgrader) http.HandlerFunc {
	return s.handleSubscription(binding, upgrader, binding.SubscribeSnapshots, true)
}

// handle streams binding's raw status.
func (s *Socket) handle(binding auth.Binding, upgrader websocket.Upgrader) http.HandlerFunc {
	return s.handleSubscription(binding, upgrader, binding.Subscribe, false)
}

// handleSubscription upgrades the request and writes each status subscribe
// delivers, filtered for the caller, until either side closes. A normalized
// stream carries snapshots any caller may open; a raw one requires account
// management, checked before the upgrade and again before every write.
func (s *Socket) handleSubscription(
	binding auth.Binding,
	upgrader websocket.Upgrader,
	subscribe func() (auth.Subscription, error),
	normalized bool,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !binding.Available() {
			http.Error(w, fmt.Sprintf("%s auth stream unavailable", binding.ID()), http.StatusServiceUnavailable)
			return
		}

		if s.accountAccess != nil && !normalized {
			if err := s.accountAccess.RequireManage(r.Context()); err != nil {
				http.Error(w, "permission denied", http.StatusForbidden)
				return
			}
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetReadLimit(1024)

		subscription, err := subscribe()
		if err != nil {
			return
		}
		defer subscription.Close()

		streamCtx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go writeStatuses(streamCtx, conn, subscription, func(status any) (any, error) {
			if s.accountAccess == nil {
				if normalized {
					return binding.Snapshot(), nil
				}
				return binding.Status(), nil
			}
			if normalized {
				return s.accountAccess.Visible(streamCtx, binding.ID(), binding.Snapshot())
			}
			if err := s.accountAccess.RequireManage(streamCtx); err != nil {
				return nil, err
			}
			return binding.Status(), nil
		})

		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}
}

// writeStatuses writes the filtered status to conn on every update, and at
// least every 15 seconds so a revoked permission takes effect without a
// provider event. It stops when ctx ends, the subscription closes, the filter
// refuses, or a write fails.
func writeStatuses(ctx context.Context, conn *websocket.Conn, subscription auth.Subscription, filter func(any) (any, error)) {
	defer conn.Close()
	for {
		tick, cancel := context.WithTimeout(ctx, 15*time.Second)
		status, ok := subscription.Next(tick)
		expired := tick.Err() == context.DeadlineExceeded
		cancel()
		if ctx.Err() != nil || (!ok && !expired) {
			return
		}
		var err error
		status, err = filter(status)
		if err != nil {
			return
		}
		_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if err := conn.WriteJSON(status); err != nil {
			return
		}
	}
}
