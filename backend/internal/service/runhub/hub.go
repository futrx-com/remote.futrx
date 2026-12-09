package runhub

import (
	"context"
	"log"
	"sync"
	"time"

	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type EventStore interface {
	ReadEvents(ctx context.Context, chatID servicechat.ID) ([]servicechat.Event, error)
	ReadEventsAfter(ctx context.Context, chatID servicechat.ID, afterSeq int64) ([]servicechat.Event, error)
	AppendEvent(ctx context.Context, chatID servicechat.ID, ev servicechat.Event) (servicechat.Event, error)
}

type Hub struct {
	store              EventStore
	streamStore        servicechat.StreamEventAppender
	mu                 sync.Mutex
	rooms              map[servicechat.ID]*room
	runningSubscriber  func(servicechat.ID, bool)
	finishedSubscriber func(servicechat.ID, bool)
}

type room struct {
	lifecycleMu    sync.Mutex
	emitMu         sync.Mutex
	mu             sync.Mutex
	subs           map[*Subscription]struct{}
	running        *runState
	nextRun        uint64
	persistenceErr error

	// Guarded by emitMu. Only consecutive text and reasoning events can wait.
	pending         []servicechat.Event
	flushTimer      *time.Timer
	lastStreamWrite time.Time
}

type runState struct {
	id              uint64
	handoff         *servicechat.HandoffCompaction
	cancel          context.CancelFunc
	cancelRequested bool
}

const (
	subscriptionLiveBuffer = 4096
	streamBatchInterval    = 16 * time.Millisecond
	streamBatchSize        = 32
)

type Subscription struct {
	room   *room
	events chan servicechat.Event
	mu     sync.Mutex
	closed bool
}

func New(store EventStore) *Hub {
	streamStore, _ := store.(servicechat.StreamEventAppender)
	return &Hub{
		store:       store,
		streamStore: streamStore,
		rooms:       map[servicechat.ID]*room{},
	}
}

func (h *Hub) SetRunningSubscriber(fn func(servicechat.ID, bool)) {
	h.mu.Lock()
	h.runningSubscriber = fn
	h.mu.Unlock()
}

// SetFinishedSubscriber installs a lightweight end-of-run notification. The
// callback must not start a run synchronously under the lifecycle gate.
func (h *Hub) SetFinishedSubscriber(fn func(servicechat.ID, bool)) {
	h.mu.Lock()
	h.finishedSubscriber = fn
	h.mu.Unlock()
}

func (h *Hub) room(chatID servicechat.ID) *room {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r, ok := h.rooms[chatID]; ok {
		return r
	}
	r := &room{subs: map[*Subscription]struct{}{}}
	h.rooms[chatID] = r
	return r
}

func (h *Hub) Subscribe(ctx context.Context, chatID servicechat.ID) (*Subscription, error) {
	return h.SubscribeAfter(ctx, chatID, 0)
}

func (h *Hub) SubscribeAfter(
	ctx context.Context,
	chatID servicechat.ID,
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

	var replay []servicechat.Event
	var historyVersion string
	if source, ok := h.store.(servicechat.HistoryVersionSource); ok {
		var err error
		historyVersion, err = source.HistoryVersion(ctx, chatID)
		if err != nil {
			return nil, err
		}
	}
	if h.store != nil {
		var events []servicechat.Event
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
		events: make(chan servicechat.Event, len(replay)+subscriptionLiveBuffer),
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

func (s *Subscription) Events() <-chan servicechat.Event {
	return s.events
}

func (s *Subscription) Close() {
	s.room.mu.Lock()
	delete(s.room.subs, s)
	s.room.mu.Unlock()
	s.closeChannel()
}

func (s *Subscription) SendTransient(ev servicechat.Event) {
	_ = s.trySend(ev)
}

func (s *Subscription) trySend(ev servicechat.Event) bool {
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

func (s *Subscription) closeChannel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	close(s.events)
}

func (h *Hub) Emit(chatID servicechat.ID, ev servicechat.Event) {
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
		wait := time.Until(r.lastStreamWrite.Add(streamBatchInterval))
		if wait > 0 && len(r.pending) < streamBatchSize {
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

// Caller holds emitMu, including across the commit and its broadcast.
func (h *Hub) flushStream(id servicechat.ID, r *room) bool {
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

func (h *Hub) appendFailed(id servicechat.ID, r *room, err error) {
	log.Printf("chat %s append: %v", id, err)
	r.mu.Lock()
	r.persistenceErr = err
	r.broadcastLocked(servicechat.Event{T: time.Now().UnixMilli(), Type: "error", Message: "Conversation could not be saved. The run was stopped."})
	r.mu.Unlock()
	h.CancelRun(id)
}

// PersistenceError prevents a caller from advancing a session bookmark after
// any event in the run failed to commit. StartRun resets it for a new attempt.
func (h *Hub) PersistenceError(chatID servicechat.ID) error {
	r := h.room(chatID)
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	h.flushStream(chatID, r)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.persistenceErr
}

func (h *Hub) BroadcastTransient(chatID servicechat.ID, ev servicechat.Event) {
	r := h.room(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.broadcastLocked(ev)
}

func (r *room) broadcastLocked(ev servicechat.Event) {
	for sub := range r.subs {
		if sub.trySend(ev) {
			continue
		}
		delete(r.subs, sub)
		sub.closeChannel()
	}
}

func (r *room) syncEventLocked() servicechat.Event {
	ev := servicechat.Event{T: time.Now().UnixMilli(), Type: "sync", Running: r.running != nil}
	if r.running != nil {
		ev.Handoff = r.running.handoff
	}
	return ev
}

// BeginHandoffCompaction publishes the native operation to current and reconnecting clients.
func (h *Hub) BeginHandoffCompaction(chatID servicechat.ID, from, to servicechat.Provider) func() {
	r := h.room(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	run := r.running
	if run == nil {
		return func() {}
	}
	handoff := &servicechat.HandoffCompaction{From: from, To: to}
	run.handoff = handoff
	r.broadcastLocked(r.syncEventLocked())
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.running == run && run.handoff == handoff {
			run.handoff = nil
			r.broadcastLocked(r.syncEventLocked())
		}
	}
}

func (h *Hub) StartRun(chatID servicechat.ID, cancel context.CancelFunc) (uint64, bool) {
	return h.StartRunWhen(chatID, cancel, nil)
}

// StartRunWhen checks a queued intent under the same lifecycle lock as branch
// mutation and cancellation. The condition may not re-enter this lifecycle.
func (h *Hub) StartRunWhen(chatID servicechat.ID, cancel context.CancelFunc, condition func() bool) (uint64, bool) {
	r := h.room(chatID)
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	r.mu.Lock()
	running := r.running != nil
	r.mu.Unlock()
	if running || (condition != nil && !condition()) {
		return 0, false
	}
	r.mu.Lock()
	r.nextRun++
	r.persistenceErr = nil
	id := r.nextRun
	r.running = &runState{id: id, cancel: cancel}
	r.broadcastLocked(r.syncEventLocked())
	r.mu.Unlock()
	h.publishRunning(chatID, true)
	return id, true
}

// MutateLifecycle runs a chat mutation without racing admission of a run.
// The callback may use ordinary repository notifications.
func (h *Hub) MutateLifecycle(chatID servicechat.ID, mutate func() error) error {
	r := h.room(chatID)
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	return mutate()
}

// MutateIdle also requires that the chat have no live run.
func (h *Hub) MutateIdle(chatID servicechat.ID, mutate func() error) error {
	return h.MutateLifecycle(chatID, func() error {
		if h.IsRunning(chatID) {
			return servicechat.ErrChatRunning
		}
		return mutate()
	})
}

func (h *Hub) FinishRun(chatID servicechat.ID, runID uint64) {
	r := h.room(chatID)
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	r.emitMu.Lock()
	h.flushStream(chatID, r)
	r.lastStreamWrite = time.Time{}
	r.mu.Lock()
	changed := false
	cancelled := false
	if r.running != nil && r.running.id == runID {
		cancelled = r.running.cancelRequested
		r.running = nil
		r.broadcastLocked(r.syncEventLocked())
		changed = true
	}
	r.mu.Unlock()
	r.emitMu.Unlock()
	if changed {
		h.publishRunning(chatID, false)
		h.mu.Lock()
		fn := h.finishedSubscriber
		h.mu.Unlock()
		if fn != nil {
			fn(chatID, cancelled)
		}
	}
}

func (h *Hub) IsRunning(chatID servicechat.ID) bool {
	r := h.room(chatID)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running != nil
}

func (h *Hub) Cancel(ctx context.Context, chatID servicechat.ID) error {
	h.CancelRun(chatID)
	return nil
}

func (h *Hub) CancelRun(chatID servicechat.ID) bool {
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

func (h *Hub) publishRunning(chatID servicechat.ID, running bool) {
	h.mu.Lock()
	fn := h.runningSubscriber
	h.mu.Unlock()
	if fn != nil {
		fn(chatID, running)
	}
}
