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

// JobPoller refreshes open jobs between lines after the foreground turn ends.
type JobPoller interface {
	PollJobs() Output
}

// Finisher is a Protocol that holds events until the CLI's output ends,
// such as items the CLI may still complete after its turn did. The platform
// calls Finish once, after the last stdout line and before it records how
// the process ended; its writes are dropped, as the CLI no longer reads.
type Finisher interface {
	Protocol
	Finish() Output
}

// Pusher is a Protocol, used with Machine.Converse, that also writes
// between stdout lines: a JSON-RPC client whose caller sends its next
// request after work of its own, such as reading a file the CLI wrote, or
// closes the input when it is done. Converse writes every Output received
// from Pushes in order with Decode's, until the conversation ends; their
// events are ignored. A sender must stop sending once Converse returned.
type Pusher interface {
	Protocol
	Pushes() <-chan Output
}

// ProtocolEnvironment is a Protocol, used with Machine.Converse, whose
// process needs variables of its own, such as a token a local server the
// CLI starts checks. Converse adds Environment's NAME=value pairs to the
// platform's, replacing any of the same name; a variable the platform owns
// is refused with ErrInvalidManifest. The one exception is the manifest's
// home variable (Home.EnvVar) set to a folder from Machine.PrivateDir, which
// runs the CLI in that private home, such as one holding only what Link
// placed there. A run takes its variables from LaunchSpec.Env instead.
type ProtocolEnvironment interface {
	Protocol
	Environment() []string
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
