package service

import (
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspacehub"
)

// Hub fans workspace events out to every subscription without blocking.
type Hub struct {
	mu   sync.Mutex
	subs map[*Subscription]struct{}
}

// Event is one change to the workspace, as the socket sends it.
type Event struct {
	Type    string        `json:"type"`
	Chat    *chat.Meta    `json:"chat,omitempty"`
	Project *project.Meta `json:"project,omitempty"`
	ID      string        `json:"id,omitempty"`

	Notification *Notification `json:"notification,omitempty"`
}

// Notification is an alert to show the person it is addressed to.
type Notification struct {
	ChatID string `json:"chatId,omitempty"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
}

// Subscription is one subscriber's buffered queue of events.
type Subscription struct {
	hub    *Hub
	events chan Event
	mu     sync.Mutex
	closed bool
	// alertsFor is whose notifications this subscriber receives, or "" for
	// none. It is guarded by the hub's mutex.
	alertsFor string
}

// NewHub returns a Hub with no subscribers.
func NewHub() *Hub {
	return &Hub{subs: map[*Subscription]struct{}{}}
}

// Subscribe registers a subscriber for every event published from now on.
func (h *Hub) Subscribe() *Subscription {
	sub := &Subscription{
		hub:    h,
		events: make(chan Event, workspacehub.SubscriptionBuffer),
	}
	h.mu.Lock()
	h.subs[sub] = struct{}{}
	h.mu.Unlock()
	return sub
}

// PublishChatUpsert reports that the chat was created or changed.
func (h *Hub) PublishChatUpsert(meta chat.Meta) {
	h.Publish(Event{Type: workspacehub.EventChatUpsert, Chat: &meta})
}

// PublishChatDelete reports that the chat with id was deleted.
func (h *Hub) PublishChatDelete(id chat.ID) {
	h.Publish(Event{Type: workspacehub.EventChatDelete, ID: string(id)})
}

// PublishProjectUpsert reports that project was created or changed.
func (h *Hub) PublishProjectUpsert(project project.Meta) {
	h.Publish(Event{Type: workspacehub.EventProjectUpsert, Project: &project})
}

// PublishProjectDelete reports that the project with id was deleted.
func (h *Hub) PublishProjectDelete(id project.ID) {
	h.Publish(Event{Type: workspacehub.EventProjectDelete, ID: string(id)})
}

// PublishNotification queues the notification for the subscribers receiving
// email's alerts, and reports whether there was one.
func (h *Hub) PublishNotification(email string, notification Notification) bool {
	ev := Event{Type: workspacehub.EventNotification, Notification: &notification}
	h.mu.Lock()
	defer h.mu.Unlock()
	delivered := false
	for sub := range h.subs {
		if sub.alertsFor == "" || !strings.EqualFold(sub.alertsFor, email) {
			continue
		}
		if sub.trySend(ev) {
			delivered = true
			continue
		}
		delete(h.subs, sub)
		sub.close()
	}
	return delivered
}

// Publish queues ev for every subscriber, dropping any whose buffer is full.
func (h *Hub) Publish(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		if sub.trySend(ev) {
			continue
		}
		delete(h.subs, sub)
		sub.close()
	}
}

// receiveAlerts also sends this subscriber email's notifications.
func (s *Subscription) receiveAlerts(email string) {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	s.alertsFor = email
}

// Events returns the channel events arrive on, closed when the subscription ends.
func (s *Subscription) Events() <-chan Event {
	return s.events
}

// Close unsubscribes and closes the events channel. It is safe to repeat.
func (s *Subscription) Close() {
	s.hub.mu.Lock()
	delete(s.hub.subs, s)
	s.hub.mu.Unlock()
	s.close()
}

// trySend queues ev and reports whether it fit in an open subscription.
func (s *Subscription) trySend(ev Event) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	select {
	case s.events <- ev:
		return true
	default:
		return false
	}
}

// close closes the events channel once.
func (s *Subscription) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	close(s.events)
}
