package run

import "errors"

var (
	ErrCLIOverrides      = errors.New("invalid or unsupported systemPrompt or tools for this harness")
	ErrCLIStreamRequired = errors.New("custom tools require streaming")
	ErrCLISelection      = errors.New("unsupported harness, model, reasoning effort or account")
	ErrCLIGrant          = errors.New("CLI access denied")
	ErrCLIInput          = errors.New("expected a nonempty prompt of at most 32768 bytes")
	// ErrPromptAlreadyRunning means a run was started on a chat whose
	// previous run has not finished.
	ErrPromptAlreadyRunning = errors.New("a previous prompt is still running")
	// ErrUnsupportedHarnessScope means the chat's agent cannot run in the
	// chat's scope: on the host, or in a project container.
	ErrUnsupportedHarnessScope = errors.New("agent does not support this chat execution scope")
	// ErrMaintenance means an infrastructure update holds the maintenance
	// window, so no new run may start.
	ErrMaintenance = errors.New("an infrastructure update is recycling workspaces; prompts will be available when it finishes")
	// ErrSetupRepairRunning means an automatic setup repair holds the
	// project, so no other run may start in it.
	ErrSetupRepairRunning = errors.New("project setup is being repaired; follow the Automatic setup repair chat and retry when it finishes")
	// ErrNoPendingInteraction means an answer arrived for a chat without an
	// active run, or without an interaction id and result.
	ErrNoPendingInteraction = errors.New("no active agent interaction for this chat")
	// ErrInteractionQueueFull means the active run has not consumed the
	// answers already waiting for it.
	ErrInteractionQueueFull = errors.New("agent interaction response queue is full")
	// ErrHandoffFromImportOwner means an imported session belongs to the
	// giver, so the receiver starts fresh from the owner's retained history.
	ErrHandoffFromImportOwner = errors.New("start a fresh receiver session from the import owner's retained history")
	// ErrNoHistoryFits means not even the newest retained history fits the
	// receiver's context, so the handoff stops.
	ErrNoHistoryFits = errors.New("cannot continue this handoff because none of the retained history fits in the receiver's available context")
	// ErrUnmeasuredHandoff means the receiver's token budget could not be
	// measured, so the receiver decides whether a candidate fits.
	ErrUnmeasuredHandoff = errors.New("exact handoff token budget unavailable")
)

// ErrGiverAccountUnavailable is returned when the account that holds a
// chat's history is gone or not usable by the sender and the receiver must
// continue from that account's home, which Remote's records cannot rebuild.
// Any other handoff falls back to Remote's records of the chat.
var ErrGiverAccountUnavailable = errors.New("the original handoff account is unavailable: this chat's history belongs to an account you can no longer use; restore access to it, or start a new chat")

// ErrHandoffKeptOverflowing is returned when a receiver rejected a handoff
// as too long until no history was left to leave out.
var ErrHandoffKeptOverflowing = errors.New("the receiver kept rejecting this message as too long, even with less history; shorten the message, attach long text as a file, or start a new chat")

// ErrReceiverViewsNoImages is returned when a handoff's receiving model
// cannot view images, so an image in history is left out rather than saved.
var ErrReceiverViewsNoImages = errors.New("the receiving model cannot view images")
