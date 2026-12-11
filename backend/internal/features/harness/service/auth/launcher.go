package auth

import (
	"context"
	"io"
)

// Launcher starts a provider CLI's login command on this host. CodeService and
// DeviceService own the login session; the launcher only runs the process.
type Launcher interface {
	// Installed reports whether command can be found on the PATH.
	Installed(command string) bool
	// StartTerminal starts command on a pseudo-terminal and stops it when ctx
	// ends.
	StartTerminal(ctx context.Context, command Command) (Terminal, error)
	// Start starts command with its standard output and error sent to output,
	// and stops it when ctx ends.
	Start(ctx context.Context, command Command, output io.Writer) (Process, error)
}

// Command is a login command and the environment it runs with.
type Command struct {
	Name string
	Args []string
	// Env, when set, returns the command's environment given the server's.
	Env func([]string) []string
}

// Terminal is a command running on a pseudo-terminal: reads return what it
// prints, writes type into it, and Close releases the terminal.
type Terminal interface {
	io.ReadWriteCloser
	// Wait waits for the command to exit and returns its exit error.
	Wait() error
}

// Process is a running login command.
type Process interface {
	// Wait waits for the command to exit and returns its exit error.
	Wait() error
}
