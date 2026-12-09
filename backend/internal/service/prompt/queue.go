package prompt

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/project"
)

const (
	maxQueueSize     = 32
	maxQueueTotal    = 512
	maxQueuedText    = 64 << 10
	maxQueueReceipts = 4096
)

var (
	ErrInvalidQueuedPrompt = errors.New("invalid queued prompt")
	ErrPromptQueueFull     = errors.New("prompt queue is full")
)

// QueuedPrompt is visible only to the account that queued it. A failed prompt
// is not retried automatically, since it may need a permission or setup change.
type QueuedPrompt struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Failed bool   `json:"failed,omitempty"`
	Stale  bool   `json:"stale,omitempty"`
}

type QueueSnapshot struct {
	Prompts  []QueuedPrompt `json:"prompts"`
	Paused   bool           `json:"paused,omitempty"`
	Accepted []string       `json:"accepted,omitempty"`
}

type queuedInput struct {
	input      StartInput
	prompt     QueuedPrompt
	admitted   bool
	removed    bool
	retrySince time.Time
}

type queueRoom struct {
	items   []*queuedInput
	paused  bool
	working bool
	retry   *time.Timer
}

type queueReceipt struct {
	chatID servicechat.ID
	owner  string
	id     string
}

// Queue schedules prompts for the life of this server process. It deliberately
// does not claim durability across server restarts. It never holds the queue
// mutex while performing permission checks or starting a run.
type Queue struct {
	mu          sync.Mutex
	rooms       map[servicechat.ID]*queueRoom
	size        int
	receipts    map[queueReceipt]struct{}
	receiptRing [maxQueueReceipts]queueReceipt
	receiptNext int
	running     func(servicechat.ID) bool
	start       func(StartInput) (RunHandle, error)
	changed     func(servicechat.ID)
}

func NewQueue(
	running func(servicechat.ID) bool,
	start func(StartInput) (RunHandle, error),
	changed func(servicechat.ID),
) *Queue {
	return &Queue{
		rooms:    make(map[servicechat.ID]*queueRoom),
		receipts: make(map[queueReceipt]struct{}),
		running:  running, start: start, changed: changed,
	}
}

func (q *Queue) Add(id string, input StartInput) error {
	if len(id) == 0 || len(id) > 128 || strings.TrimSpace(input.Prompt) == "" || len(input.Prompt) > maxQueuedText {
		return ErrInvalidQueuedPrompt
	}
	key := queueReceipt{input.ChatID, input.Actor.Email, id}
	q.mu.Lock()
	if _, known := q.receipts[key]; known {
		q.mu.Unlock()
		return nil
	}
	r := q.rooms[input.ChatID]
	if r != nil {
		for _, item := range r.items {
			if item.prompt.ID == id && item.input.Actor.Email == input.Actor.Email {
				q.mu.Unlock()
				return nil
			}
		}
	}
	if q.size >= maxQueueTotal || (r != nil && len(r.items) >= maxQueueSize) {
		q.mu.Unlock()
		return ErrPromptQueueFull
	}
	if r == nil {
		r = &queueRoom{}
		q.rooms[input.ChatID] = r
	}
	r.items = append(r.items, &queuedInput{input: input, prompt: QueuedPrompt{ID: id, Text: input.Prompt}})
	q.size++
	q.startWorkerLocked(input.ChatID, r)
	q.mu.Unlock()
	q.changed(input.ChatID)
	return nil
}

func (q *Queue) Snapshot(chatID servicechat.ID, owner string) QueueSnapshot {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := QueueSnapshot{Prompts: []QueuedPrompt{}}
	if r := q.rooms[chatID]; r != nil {
		for _, item := range r.items {
			if item.input.Actor.Email == owner {
				if item.admitted {
					out.Accepted = append(out.Accepted, item.prompt.ID)
				} else {
					out.Prompts = append(out.Prompts, item.prompt)
				}
			}
		}
		if r.paused {
			for _, p := range out.Prompts {
				if !p.Failed && !p.Stale {
					out.Paused = true
					break
				}
			}
		}
	}
	// A reconnect might have missed the acknowledgement, even if the run
	// already started. Recent receipts include no text and are owner-scoped.
	for i := 0; i < len(q.receiptRing) && len(out.Accepted) < 32; i++ {
		entry := q.receiptRing[(q.receiptNext+len(q.receiptRing)-1-i)%len(q.receiptRing)]
		if entry.chatID == chatID && entry.owner == owner && entry.id != "" {
			out.Accepted = append(out.Accepted, entry.id)
		}
	}
	return out
}

func (q *Queue) Remove(chatID servicechat.ID, owner, id string) {
	q.remove(chatID, owner, func(item *queuedInput) bool { return item.prompt.ID == id })
}

// Rewind invalidates the whole previous branch while the chat lifecycle gate
// is held. The rewinder's queue is cleared as before; other actors keep private
// visibility that their old-branch messages need to be reviewed and resubmitted.
func (q *Queue) Rewind(chatID servicechat.ID, owner string) {
	q.mu.Lock()
	r := q.rooms[chatID]
	if r == nil {
		q.mu.Unlock()
		return
	}
	changed := false
	for i := len(r.items) - 1; i >= 0; i-- {
		item := r.items[i]
		// An admitted run that just finished may still be reporting its result.
		if item.admitted {
			continue
		}
		if item.input.Actor.Email == owner {
			q.consumeLocked(r, i)
		} else {
			item.prompt.Stale = true
		}
		changed = true
	}
	q.cleanupLocked(chatID, r)
	q.mu.Unlock()
	if changed {
		q.changed(chatID)
	}
}

// Forget drops pending prompts when the chat itself is deleted.
func (q *Queue) Forget(chatID servicechat.ID) {
	q.mu.Lock()
	r := q.rooms[chatID]
	if r != nil {
		for len(r.items) > 0 {
			q.consumeLocked(r, len(r.items)-1)
		}
		q.cleanupLocked(chatID, r)
	}
	q.mu.Unlock()
	if r != nil {
		q.changed(chatID)
	}
}

func (q *Queue) remove(chatID servicechat.ID, owner string, matches func(*queuedInput) bool) {
	q.mu.Lock()
	r := q.rooms[chatID]
	if r == nil {
		q.mu.Unlock()
		return
	}
	removed := false
	for i := len(r.items) - 1; i >= 0; i-- {
		item := r.items[i]
		if !item.admitted && owner == item.input.Actor.Email && matches(item) {
			q.consumeLocked(r, i)
			removed = true
		}
	}
	q.cleanupLocked(chatID, r)
	q.mu.Unlock()
	if removed {
		q.changed(chatID)
	}
}

// Pause stops future dispatch on a cancelled turn. Rewinding an active chat
// cancels first; the next queued request must not race that history mutation.
func (q *Queue) Pause(chatID servicechat.ID) {
	q.mu.Lock()
	r := q.rooms[chatID]
	changed := r != nil && !r.paused
	if changed {
		r.paused = true
	}
	q.mu.Unlock()
	if changed {
		q.changed(chatID)
	}
}

func (q *Queue) Resume(chatID servicechat.ID, owner string) {
	q.mu.Lock()
	r := q.rooms[chatID]
	changed := false
	if r != nil && r.paused {
		for _, item := range r.items {
			if item.input.Actor.Email == owner && !item.prompt.Failed && !item.prompt.Stale {
				r.paused = false
				q.startWorkerLocked(chatID, r)
				changed = true
				break
			}
		}
	}
	q.mu.Unlock()
	if changed {
		q.changed(chatID)
	}
}

// RunFinished is safe to call from a run lifecycle hook. Dispatch (and any
// re-entry to that lifecycle) happens on a separate goroutine.
func (q *Queue) RunFinished(chatID servicechat.ID, cancelled bool) {
	if cancelled {
		q.Pause(chatID)
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if r := q.rooms[chatID]; r != nil {
		q.startWorkerLocked(chatID, r)
	}
}

func (q *Queue) startWorkerLocked(id servicechat.ID, r *queueRoom) {
	if !r.working && !r.paused && r.retry == nil {
		r.working = true
		go q.drain(id, r)
	}
}

func (q *Queue) drain(id servicechat.ID, r *queueRoom) {
	for {
		q.mu.Lock()
		var item *queuedInput
		if !r.paused && !q.running(id) {
			for _, candidate := range r.items {
				if !candidate.prompt.Failed && !candidate.prompt.Stale && !candidate.admitted {
					item = candidate
					break
				}
			}
		}
		if item == nil {
			r.working = false
			q.cleanupLocked(id, r)
			q.mu.Unlock()
			return
		}
		q.mu.Unlock()

		input := item.input
		input.BeforeStart = func() bool {
			q.mu.Lock()
			defer q.mu.Unlock()
			if r.paused || item.removed || item.prompt.Stale {
				return false
			}
			item.admitted = true
			return true
		}
		handle, err := q.start(input)

		q.mu.Lock()
		if err != nil {
			item.admitted = false
		}
		switch {
		case item.removed || errors.Is(err, ErrQueuedPromptInvalidated):
			// Cancel, removal, rewind or deletion won the lifecycle.
		case errors.Is(err, ErrPromptAlreadyRunning) && q.running(id):
			// A non-queued prompt won admission. Its finish will wake us.
			r.working = false
			q.mu.Unlock()
			return
		case isRetryableQueueAdmission(err) && item.retryWithin(time.Now()):
			r.working = false
			r.retry = time.AfterFunc(2*time.Second, func() {
				q.mu.Lock()
				defer q.mu.Unlock()
				r.retry = nil
				if q.rooms[id] == r {
					q.startWorkerLocked(id, r)
				}
			})
			q.mu.Unlock()
			return
		case err != nil:
			item.prompt.Failed = true
		default:
			// Once admitted, an uncertain or failed provider run is never
			// retried by the queue: it may already have had side effects.
			item.admitted = true
			if handle.Done == nil {
				q.finishLocked(r, item, nil)
			} else {
				go q.awaitRun(id, r, item, handle.Done)
			}
		}
		q.mu.Unlock()
		q.changed(id)
	}
}

func (q *Queue) awaitRun(id servicechat.ID, r *queueRoom, item *queuedInput, done <-chan RunResult) {
	result, ok := <-done
	if !ok {
		result.Err = errors.New("queued run ended without a result")
	}
	q.mu.Lock()
	q.finishLocked(r, item, result.Err)
	q.cleanupLocked(id, r)
	q.mu.Unlock()
	q.changed(id)
}

func (q *Queue) finishLocked(r *queueRoom, item *queuedInput, err error) {
	item.admitted = false
	if err != nil && !errors.Is(err, context.Canceled) {
		item.prompt.Failed = true
		return
	}
	for i, current := range r.items {
		if current == item {
			q.consumeLocked(r, i)
			break
		}
	}
}

func isRetryableQueueAdmission(err error) bool {
	return errors.Is(err, ErrMaintenance) || errors.Is(err, ErrSetupRepairRunning) ||
		errors.Is(err, project.ErrProjectBusy) || errors.Is(err, ErrPromptAlreadyRunning)
}

func (item *queuedInput) retryWithin(now time.Time) bool {
	if item.retrySince.IsZero() {
		item.retrySince = now
	}
	return now.Sub(item.retrySince) < 2*time.Minute
}

func (q *Queue) cleanupLocked(id servicechat.ID, r *queueRoom) {
	if q.rooms[id] != r || len(r.items) != 0 || r.working {
		return
	}
	if r.retry != nil {
		r.retry.Stop()
	}
	delete(q.rooms, id)
}

func (q *Queue) consumeLocked(r *queueRoom, i int) {
	item := r.items[i]
	item.removed = true
	key := queueReceipt{item.input.ChatID, item.input.Actor.Email, item.prompt.ID}
	delete(q.receipts, q.receiptRing[q.receiptNext])
	q.receiptRing[q.receiptNext] = key
	q.receiptNext = (q.receiptNext + 1) % len(q.receiptRing)
	q.receipts[key] = struct{}{}
	copy(r.items[i:], r.items[i+1:])
	r.items[len(r.items)-1] = nil
	r.items = r.items[:len(r.items)-1]
	q.size--
}
