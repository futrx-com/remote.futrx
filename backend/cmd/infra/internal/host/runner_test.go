package host

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestOutputCopiesTheCompleteStandardError(t *testing.T) {
	// The marker is followed by more than an ExitError keeps.
	script := `echo MARKER >&2; head -c 8192 /dev/zero | tr '\0' x >&2; exit 3`
	var full strings.Builder
	_, err := Exec{}.Output(context.Background(), Cmd("sh", "-c", script).WithStderr(&full))
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 3 {
		t.Fatalf("Output error = %v; want exit status 3", err)
	}
	if strings.Contains(exit.Stderr, "MARKER") {
		t.Fatal("the ExitError tail unexpectedly kept the start of standard error")
	}
	if !strings.HasPrefix(full.String(), "MARKER\n") || len(full.String()) != len("MARKER\n")+8192 {
		t.Fatalf("WithStderr received %d bytes, want the complete standard error", full.Len())
	}
}

func TestRunCopiesStandardErrorBesideTheConsole(t *testing.T) {
	var console, full strings.Builder
	err := Exec{Stdout: &strings.Builder{}, Stderr: &console}.Run(context.Background(), Cmd("sh", "-c", "echo oops >&2").WithStderr(&full))
	if err != nil {
		t.Fatal(err)
	}
	if console.String() != "oops\n" || full.String() != "oops\n" {
		t.Fatalf("console = %q, copy = %q", console.String(), full.String())
	}
}
