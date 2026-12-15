package host

import (
	"fmt"
	"io"
	"os"
)

// Console prints the installer's colored status lines. The formats match the
// log, ok, warn and err helpers in infra/lib/common.sh so shell and Go steps
// read the same in one update log.
type Console struct {
	// Out receives step, ok and warning lines.
	Out io.Writer
	// Err receives error lines.
	Err io.Writer
}

// Stdio returns a Console on the process's standard streams.
func Stdio() Console {
	return Console{Out: os.Stdout, Err: os.Stderr}
}

// Step announces a convergence step ("==> ...").
func (c Console) Step(format string, args ...any) {
	fmt.Fprintf(c.Out, "\n\033[1;36m==> %s\033[0m\n", fmt.Sprintf(format, args...))
}

// OK reports a completed check ("✓ ...").
func (c Console) OK(format string, args ...any) {
	fmt.Fprintf(c.Out, "\033[1;32m✓\033[0m %s\n", fmt.Sprintf(format, args...))
}

// Warn reports a recoverable problem ("!! ...").
func (c Console) Warn(format string, args ...any) {
	fmt.Fprintf(c.Out, "\n\033[1;33m!! %s\033[0m\n", fmt.Sprintf(format, args...))
}

// Error reports a failure on the error stream ("✗ ...").
func (c Console) Error(format string, args ...any) {
	fmt.Fprintf(c.Err, "\n\033[1;31m✗ %s\033[0m\n", fmt.Sprintf(format, args...))
}

// Printf writes an unstyled line to the output stream.
func (c Console) Printf(format string, args ...any) {
	fmt.Fprintf(c.Out, format, args...)
}

// Errorf writes an unstyled line to the error stream.
func (c Console) Errorf(format string, args ...any) {
	fmt.Fprintf(c.Err, format, args...)
}
