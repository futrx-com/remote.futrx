package service

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// Hub owns each chat's live run: it admits one run per chat, writes every
// event before broadcasting it, and replays history to new subscribers.
type Hub struct {
	store             EventStore
	streamStore       chatservice.StreamEventAppender
	mu                sync.Mutex
	rooms             map[chatservice.ID]*room
	runningSubscriber func(chatservice.ID, bool)
}

// EventStore is the chat event log the hub writes to and replays from. A
// store that also implements servicechat.StreamEventAppender gets streamed
// text in batches, and one that implements servicechat.HistoryVersionSource
// stamps each subscriber's first sync event with its history version.
type EventStore interface {
	ReadEvents(ctx context.Context, chatID chatservice.ID) ([]chatservice.Event, error)
	ReadEventsAfter(ctx context.Context, chatID chatservice.ID, afterSeq int64) ([]chatservice.Event, error)
	AppendEvent(ctx context.Context, chatID chatservice.ID, ev chatservice.Event) (chatservice.Event, error)
}

// room is one chat's run state and subscribers.
type room struct {
	lifecycleMu    sync.Mutex
	emitMu         sync.Mutex
	mu             sync.Mutex
	subs           map[*Subscription]struct{}
	running        *runState
	nextRun        uint64
	persistenceErr error

	// Guarded by emitMu. Only consecutive text and reasoning events can wait.
	pending         []chatservice.Event
	flushTimer      *time.Timer
	lastStreamWrite time.Time
}

// runState is the active run of a room.
type runState struct {
	id              uint64
	handoff         *chatservice.HandoffCompaction
	cancel          context.CancelFunc
	cancelRequested bool
}

// NewHub returns a Hub that writes to and replays from store. A nil store
// keeps events in memory only for live subscribers.
func NewHub(store EventStore) *Hub {
	streamStore, _ := store.(chatservice.StreamEventAppender)
	return &Hub{
		store:       store,
		streamStore: streamStore,
		rooms:       map[chatservice.ID]*room{},
	}
}

// SetRunningSubscriber installs fn, which is told whenever a chat starts or
// stops running.
func (h *Hub) SetRunningSubscriber(fn func(chatservice.ID, bool)) {
	h.mu.Lock()
	h.runningSubscriber = fn
	h.mu.Unlock()
}

// Subscribe replays a chat's whole history, then a sync event, then live
// events.
func (h *Hub) Subscribe(ctx context.Context, chatID chatservice.ID) (*Subscription, error) {
	return h.SubscribeAfter(ctx, chatID, 0)
}

// SubscribeAfter replays the chat's events after afterSeq, then a sync
// event, then live events.
func (h *Hub) SubscribeAfter(
	ctx context.Context,
	chatID chatservice.ID,
	afterSeq int64,
) (*Subscription, error) {
	r := h.room(chatID)
	// Read the branch version and its replay under the same lifecycle gate
	// used by rewind. They must describe one history snapshot.
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()

	var replay []chatservice.Event
	var historyVersion string
	if source, ok := h.store.(chatservice.HistoryVersionSource); ok {
		var err error
		historyVersion, err = source.HistoryVersion(ctx, chatID)
		if err != nil {
			return nil, err
		}
	}
	if h.store != nil {
		var events []chatservice.Event
		var err error
		if afterSeq > 0 {
			events, err = h.store.ReadEventsAfter(ctx, chatID, afterSeq)
		} else {
			events, err = h.store.ReadEvents(ctx, chatID)
		}
		if err != nil {
			return nil, err
		}
		replay = events
	}

	sub := &Subscription{
		room:   r,
		events: make(chan chatservice.Event, len(replay)+run.SubscriptionLiveBuffer),
	}
	for _, ev := range replay {
		sub.events <- ev
	}
	snapshot := r.syncEventLocked()
	snapshot.HistoryVersion = historyVersion
	sub.events <- snapshot
	r.subs[sub] = struct{}{}
	return sub, nil
}

// Emit writes ev to the chat's log and then broadcasts it. While a run is
// active, assistant text and reasoning chunks are batched into one write.
// After a write fails, the run is cancelled and no further event is
// written or broadcast until the next run starts.
func (h *Hub) Emit(chatID chatservice.ID, ev chatservice.Event) {
	r := h.room(chatID)
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	r.mu.Lock()
	running, failed := r.running != nil, r.persistenceErr != nil
	r.mu.Unlock()
	if failed {
		return
	}
	if running && h.streamStore != nil && (ev.Type == "assistant_text" || ev.Type == "thinking") {
		r.pending = append(r.pending, ev)
		// Send the first chunk immediately. Share one durable commit for
		// chunks that arrive within the next display frame.
		wait := time.Until(r.lastStreamWrite.Add(run.StreamBatchInterval))
		if wait > 0 && len(r.pending) < run.StreamBatchSize {
			if r.flushTimer == nil {
				r.flushTimer = time.AfterFunc(wait, func() {
					r.emitMu.Lock()
					defer r.emitMu.Unlock()
					h.flushStream(chatID, r)
				})
			}
			return
		}
		h.flushStream(chatID, r)
		return
	}
	if !h.flushStream(chatID, r) {
		return
	}
	r.lastStreamWrite = time.Time{}
	if h.store != nil {
		var err error
		ev, err = h.store.AppendEvent(context.Background(), chatID, ev)
		if err != nil {
			h.appendFailed(chatID, r, err)
			return
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.broadcastLocked(ev)
}

// PersistenceError prevents a caller from advancing a session bookmark after
// any event in the run failed to commit. StartRun resets it for a new attempt.
func (h *Hub) PersistenceError(chatID chatservice.ID) error {
	r := h.room(chatID)
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	h.flushStream(chatID, r)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.persistenceErr
}

// BroadcastTransient sends ev to the chat's current subscribers without
// writing it.
func (h *Hub) BroadcastTransient(chatID chatservice.ID, ev chatservice.Event) {
	r := h.room(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.broadcastLocked(ev)
}

// BeginHandoffCompaction publishes the native operation to current and reconnecting clients.
func (h *Hub) BeginHandoffCompaction(chatID chatservice.ID, from, to chatservice.Provider) func() {
	r := h.room(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	active := r.running
	if active == nil {
		return func() {}
	}
	handoff := &chatservice.HandoffCompaction{From: from, To: to}
	active.handoff = handoff
	r.broadcastLocked(r.syncEventLocked())
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.running == active && active.handoff == handoff {
			active.handoff = nil
			r.broadcastLocked(r.syncEventLocked())
		}
	}
}

// StartRun admits a run on the chat and returns its id, or false while
// another run is active. cancel is called when the run is cancelled.
func (h *Hub) StartRun(chatID chatservice.ID, cancel context.CancelFunc) (uint64, bool) {
	r := h.room(chatID)
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	r.mu.Lock()
	if r.running != nil {
		r.mu.Unlock()
		return 0, false
	}
	r.nextRun++
	r.persistenceErr = nil
	id := r.nextRun
	r.running = &runState{id: id, cancel: cancel}
	r.broadcastLocked(r.syncEventLocked())
	r.mu.Unlock()
	h.publishRunning(chatID, true)
	return id, true
}

// MutateIdle prevents a run from starting between the idle check and a
// history mutation. The callback may use ordinary repository notifications.
func (h *Hub) MutateIdle(chatID chatservice.ID, mutate func() error) error {
	r := h.room(chatID)
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	if h.IsRunning(chatID) {
		return chat.ErrChatRunning
	}
	return mutate()
}

// FinishRun ends the run runID, after writing any batched text. A stale id
// changes nothing.
func (h *Hub) FinishRun(chatID chatservice.ID, runID uint64) {
	r := h.room(chatID)
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	r.emitMu.Lock()
	h.flushStream(chatID, r)
	r.lastStreamWrite = time.Time{}
	r.mu.Lock()
	changed := false
	if r.running != nil && r.running.id == runID {
		r.running = nil
		r.broadcastLocked(r.syncEventLocked())
		changed = true
	}
	r.mu.Unlock()
	r.emitMu.Unlock()
	if changed {
		h.publishRunning(chatID, false)
	}
}

// IsRunning reports whether the chat has an active run.
func (h *Hub) IsRunning(chatID chatservice.ID) bool {
	r := h.room(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running != nil
}

// Cancel requests cancellation of the chat's active run, if any.
func (h *Hub) Cancel(ctx context.Context, chatID chatservice.ID) error {
	h.CancelRun(chatID)
	return nil
}

// CancelRun requests cancellation of the chat's active run and reports
// whether there was one. The run stays active until it finishes.
func (h *Hub) CancelRun(chatID chatservice.ID) bool {
	r := h.room(chatID)
	r.mu.Lock()
	running := r.running
	if running == nil {
		r.mu.Unlock()
		return false
	}
	if running.cancelRequested {
		r.mu.Unlock()
		return true
	}
	// Cancellation is only a request. Keep the run lock and running=true sync
	// state until the provider loop exits and FinishRun publishes the
	// authoritative terminal transition.
	running.cancelRequested = true
	r.mu.Unlock()

	running.cancel()
	return true
}

// room returns the chat's room, creating it on first use.
func (h *Hub) room(chatID chatservice.ID) *room {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r, ok := h.rooms[chatID]; ok {
		return r
	}
	r := &room{subs: map[*Subscription]struct{}{}}
	h.rooms[chatID] = r
	return r
}

// flushStream writes and broadcasts the batched text. The caller holds
// emitMu, including across the commit and its broadcast.
func (h *Hub) flushStream(id chatservice.ID, r *room) bool {
	if len(r.pending) == 0 {
		return true
	}
	if r.flushTimer != nil {
		r.flushTimer.Stop()
		r.flushTimer = nil
	}
	events := r.pending
	r.pending = nil
	if err := h.streamStore.AppendStreamEvents(context.Background(), id, events); err != nil {
		h.appendFailed(id, r, err)
		return false
	}
	r.lastStreamWrite = time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ev := range events {
		r.broadcastLocked(ev)
	}
	return true
}

// appendFailed stops the run after a write failed and tells subscribers.
func (h *Hub) appendFailed(id chatservice.ID, r *room, err error) {
	log.Printf("chat %s append: %v", id, err)
	r.mu.Lock()
	r.persistenceErr = err
	r.broadcastLocked(chatservice.Event{T: time.Now().UnixMilli(), Type: "error", Message: "Conversation could not be saved. The run was stopped."})
	r.mu.Unlock()
	h.CancelRun(id)
}

// publishRunning tells the running subscriber about a transition.
func (h *Hub) publishRunning(chatID chatservice.ID, running bool) {
	h.mu.Lock()
	fn := h.runningSubscriber
	h.mu.Unlock()
	if fn != nil {
		fn(chatID, running)
	}
}

// broadcastLocked sends ev to every subscriber, dropping and closing any
// whose buffer is full. The caller holds mu.
func (r *room) broadcastLocked(ev chatservice.Event) {
	for sub := range r.subs {
		if sub.trySend(ev) {
			continue
		}
		delete(r.subs, sub)
		sub.closeChannel()
	}
}

// syncEventLocked describes whether the room is running and any handoff in
// progress. The caller holds mu.
func (r *room) syncEventLocked() chatservice.Event {
	ev := chatservice.Event{T: time.Now().UnixMilli(), Type: "sync", Running: r.running != nil}
	if r.running != nil {
		ev.Handoff = r.running.handoff
	}
	return ev
}
