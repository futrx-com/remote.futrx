package runner

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// translator turns a Session's adapter events into the service.Events the
// chat already understands, and reports how the run ended. Content passes
// through; the session ID, interactions, and the end of the run become their
// service events. The run's completion waits for the process to exit, so an
// agent turn a background job starts still belongs to the run.
type translator struct {
	liveJobs     map[string]service.Event
	emit         func(service.Event)
	provider     service.ProviderID
	conversation string
	signIn       string
	// failure is the message of the last EventFailed, the CLI's own words,
	// and failureUsage what that failed turn spent, when the CLI said.
	failure      string
	failureUsage *service.Usage
	// reported holds the messages of the errors the CLI already showed in
	// the chat, which the run's failure does not repeat.
	reported map[string]bool
}

// newTranslator returns a translator emitting to emit for provider and
// conversation. signIn tells the user how to sign in when the run fails for
// want of a login.
func newTranslator(emit func(service.Event), provider service.ProviderID, conversation, signIn string) *translator {
	return &translator{emit: emit, provider: provider, conversation: conversation, signIn: signIn}
}

// update emits the service event of one Session update. Lines the protocol
// could not decode and events the Lifecycle refused are logged and dropped.
func (t *translator) update(update Update) {
	if update.Err != nil {
		log.Printf("%s[%s] %v", t.provider, t.conversation, update.Err)
		return
	}
	event := update.Event
	switch event.Kind {
	case adapter.EventJobStarted, adapter.EventJobFinished:
		if event.Content != nil {
			if event.Kind == adapter.EventJobStarted {
				if t.liveJobs == nil {
					t.liveJobs = map[string]service.Event{}
				}
				t.liveJobs[event.JobID] = *event.Content
			} else {
				delete(t.liveJobs, event.JobID)
			}
			t.send(*event.Content)
		}
	case adapter.EventTurnCompleted:
		if update.Transition.To == adapter.StateBackground {
			t.send(service.Event{Type: service.EventSystem, Subtype: "background_wait"})
		}

	case adapter.EventContent:
		if content := event.Content; content.Type == service.EventError && content.Status != "retrying" && content.Message != "" {
			if t.reported == nil {
				t.reported = map[string]bool{}
			}
			t.reported[content.Message] = true
		}
		t.send(*event.Content)
	case adapter.EventSessionIdentified:
		t.send(service.Event{Type: service.EventSessionUpdated, SessionID: event.SessionID, Model: event.Model})
	case adapter.EventInteractionRequested:
		interaction := event.Interaction
		kind := interaction.Kind
		if kind == "" {
			kind = adapter.InteractionProviderRequest
		}
		t.send(service.Event{
			Type: service.EventInteractionRequest, InteractionID: interaction.ID, ItemKind: service.ItemToolCall,
			ToolName: interaction.Method, Input: interaction.Payload, Status: string(kind),
		})
	case adapter.EventInteractionResolved:
		interaction := event.Interaction
		status := interaction.Status
		if status == "" {
			status = "resolved"
		}
		t.send(service.Event{
			Type: service.EventInteractionDone, InteractionID: interaction.ID,
			ToolName: interaction.Method, Status: status, Data: interaction.Answers,
		})
	case adapter.EventFailed:
		t.failure = event.Message
		if event.Usage != nil {
			t.failureUsage = event.Usage
		}
	}
}

// abandoned preserves the latest known description and logs on process loss.
// Native subagent threads have their own final collaboration snapshot.
func (t *translator) abandoned(ids []string) {
	for _, id := range ids {
		if event, ok := t.liveJobs[id]; ok {
			event.Status = "unknown"
			t.send(event)
		}
	}
}

// finish emits how the run ended and returns its error: a completion with
// the last turn's usage, checkpoint, and context size, an interruption with
// what the interrupted turn spent, or
// a failure whose error joins service.ErrRunFailed with the adapter's
// reason. A failure shows the CLI's own message, unless an error the CLI
// reported already showed it, and what the failed turn spent when the CLI
// reported them; one for want of a login tells the user
// how to sign in; and one because the context window is full, or a plan
// limit was reached, is marked so: a handoff retries the first with less
// history, and moves on from the second.
func (t *translator) finish(outcome adapter.Outcome, err error) error {
	switch outcome.Result {
	case adapter.ResultCompleted:
		completion := service.Event{
			Type: service.EventRunCompleted, NativeCheckpoint: outcome.Last.Checkpoint, ContextTokens: outcome.Last.ContextTokens,
		}
		if outcome.Last.Usage != nil {
			completion.Usage = outcome.Last.Usage.Raw()
		}
		t.send(completion)
		return nil
	case adapter.ResultInterrupted:
		interrupted := service.Event{Type: service.EventRunInterrupted}
		if outcome.Last.Usage != nil {
			interrupted.Usage = outcome.Last.Usage.Raw()
		}
		t.send(interrupted)
		return nil
	default:
		message := "run failed"
		switch {
		case t.failure != "":
			message = t.failure
		case err != nil:
			message = err.Error()
		}
		if errors.Is(err, adapter.ErrNotSignedIn) && t.signIn != "" {
			message = fmt.Sprintf("%s is not signed in: %s", t.provider, t.signIn)
		}
		if t.reported[message] {
			// The chat already shows it; the failure arrives without it.
			message = ""
		}
		failure := service.Event{Type: service.EventRunFailed, Message: message, IsError: true}
		if t.failureUsage != nil {
			failure.Usage = t.failureUsage.Raw()
		}
		switch {
		case errors.Is(err, service.ErrContextLimit):
			failure.Subtype = contextLimitSubtype
		case errors.Is(err, adapter.ErrRateLimited):
			failure.Subtype = quotaLimitSubtype
		}
		t.send(failure)
		return errors.Join(service.ErrRunFailed, err)
	}
}

// send stamps event with the time, provider, and conversation when it lacks
// them, and emits it.
func (t *translator) send(event service.Event) {
	if event.T == 0 {
		event.T = time.Now().UnixMilli()
	}
	if event.Provider == "" {
		event.Provider = t.provider
	}
	if event.ConversationID == "" {
		event.ConversationID = t.conversation
	}
	t.emit(event)
}
