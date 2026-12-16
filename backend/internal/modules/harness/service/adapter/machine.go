package adapter

import "context"

// Machine is the platform's handle on one place a CLI runs, the host or a
// project container, with one CLI home: the default login's or a saved
// account's. Through it an adapter runs its CLI and reads the CLI's own files
// outside a chat turn, for capability probes, quota reads, login checks, and
// context exports, while doing no I/O itself.
//
// The platform applies the manifest to every command: HOME, the home
// variable, and the stripped variables. Relative paths are inside the CLI
// home. An absolute path must be inside the home or a folder from
// PrivateDir, after resolving links, or the call fails with ErrOutsideHome.
type Machine interface {
	// Home returns the CLI home as the CLI sees it.
	Home() string
	// WorkDir returns the folder commands start in, with links resolved.
	WorkDir() string
	// Output runs the CLI with args and closed input, and returns its
	// standard output. A failure carries the tail of its standard error.
	Output(ctx context.Context, args ...string) ([]byte, error)
	// CombinedOutput runs the CLI with args and closed input, and returns
	// its standard output and error together, for CLIs that print help or
	// listings on stderr.
	CombinedOutput(ctx context.Context, args ...string) ([]byte, error)
	// Converse runs the CLI with args and drives protocol the way a run
	// does: Start, then Decode for every stdout line, writing their Writes.
	// It returns when the process exits or ctx ends. To finish, the protocol
	// closes the input; the platform then stops the process after a short
	// grace. Events are not interpreted: the protocol keeps what it needs.
	Converse(ctx context.Context, protocol Protocol, args ...string) error
	// ReadFile returns the contents of the file at path from byte offset
	// on; offset 0 reads it all.
	ReadFile(ctx context.Context, path string, offset int64) ([]byte, error)
	// Glob returns the files under the CLI home matching pattern, such as
	// "projects/*/<id>.jsonl", as paths relative to the home, sorted.
	Glob(ctx context.Context, pattern string) ([]string, error)
	// Remove deletes the file at path; a missing file is not an error.
	Remove(ctx context.Context, path string) error
	// PrivateDir creates a folder for the caller alone and returns its path
	// as the CLI sees it, and a function that removes it.
	PrivateDir(ctx context.Context) (string, func(), error)
	// WriteFile writes data, readable by its owner only, to the file at
	// path inside a folder from PrivateDir, such as an input too large for
	// an argument. Anywhere else it fails with ErrOutsideHome.
	WriteFile(ctx context.Context, path string, data []byte) error
	// Link creates a symbolic link at link, inside a folder from
	// PrivateDir, to target, an existing path inside the CLI home, and
	// creates link's missing parent folders. It lets a conversation show a
	// CLI one part of its home, such as one session, in a private home (see
	// ProtocolEnvironment). A link anywhere else, or a target outside the
	// home, fails with ErrOutsideHome; an existing link is an error.
	Link(ctx context.Context, target, link string) error
	// Fetch GETs url from inside the machine and returns the body, for a
	// CLI that serves what an adapter needs from a local server it started
	// with Converse. The URL must be http on the machine's loopback
	// (ErrFetchNotLocal), and headers, such as a token, never reach a
	// command line. A response other than 2xx is an error.
	Fetch(ctx context.Context, url string, headers map[string]string) ([]byte, error)
}

// Login is one sign-in a platform call is made for: the sign-in method,
// the default login or a saved account, and where its CLI runs or its keys.
type Login struct {
	// ModelProvider pins a multi-provider CLI to the assigned vendor.
	ModelProvider string
	// Method is the ID of the sign-in method this login uses.
	Method string
	// AccountID is the saved account, or empty for the default login.
	AccountID string
	// Machine runs the CLI with this login's home. It is nil when there is
	// nowhere to run it, such as an API-key login read outside a project.
	Machine Machine
	// Keys are the values of an AuthAPIKey method's fields, by variable
	// name, and empty otherwise.
	Keys map[string]string
}
