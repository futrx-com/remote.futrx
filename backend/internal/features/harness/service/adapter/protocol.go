package adapter

import "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"

// Protocol is the state of one process's conversation with the platform. It
// performs no I/O: the platform writes Output.Writes to the process's stdin
// and passes every stdout line to Decode. One shape fits both kinds of CLI:
//
//   - A one-way stream (print mode with JSON lines) decodes events and, when
//     the prompt goes on stdin, writes it in Start and closes the input.
//   - A two-way session (JSON-RPC such as the Codex app-server or ACP)
//     writes its handshake in Start, answers responses in Decode, and turns
//     Send into requests such as starting, steering, or interrupting a turn.
//
// Calls are never concurrent.
type Protocol interface {
	// Start runs once, right after the process starts.
	Start() (Output, error)
	// Decode reads one stdout line, without its newline. An error is logged
	// and the line skipped; it does not end the run.
	Decode(line []byte) (Output, error)
	// Send turns platform input into writes, after the Lifecycle accepted
	// it. It returns ErrInputUnsupported to refuse; a refused interrupt
	// falls back to signalling the process.
	Send(input Input) (Output, error)
}

// Output is what one Protocol call produced: events for the Lifecycle and
// the chat, bytes for stdin, and whether to close stdin after them.
type Output struct {
	Events []Event
	// Writes are written to stdin in order, exactly as given; a
	// line-delimited protocol ends each with a newline.
	Writes [][]byte
	// CloseInput closes stdin after Writes. Later input is refused with
	// ErrSessionClosed, except an interrupt, which then signals the process.
	CloseInput bool
}

// Input is something the platform sends the CLI: a user turn, steering for
// the turn in progress, an answer to an interaction, or an interrupt.
type Input struct {
	Kind InputKind
	// Message is what InputTurn and InputSteer send, checked with
	// Message.Validate.
	Message Message
	// Answer is InputAnswer's reply; Answer.ID names the Interaction.
	Answer service.InteractionResponse
}

// InputKind names what an Input asks for, such as InputTurn or
// InputInterrupt.
type InputKind string
