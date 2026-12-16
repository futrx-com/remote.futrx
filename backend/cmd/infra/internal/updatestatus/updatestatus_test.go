package updatestatus

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testTime is a fixed clock reading.
var testTime = time.Unix(1700000000, 0)

func TestProgressMatchesTheShellFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update", "progress.json")
	progress := Progress{Path: path, Now: func() time.Time { return testTime }}
	progress.Write("workspace-migration", "Recycling \"important\" <workspaces>\n")
	want := "{\"phase\":\"workspace-migration\",\"message\":\"Recycling \\\"important\\\" <workspaces>\\n\",\"updatedAt\":1700000000}\n"
	if got := read(t, path); got != want {
		t.Fatalf("progress = %q, want %q", got, want)
	}
	assertMode(t, path, 0o600)
	assertMode(t, filepath.Dir(path), 0o700)
}

func TestProgressWithoutAPathIsANoOp(t *testing.T) {
	NewProgress("").Write("finishing", "done")
}

func TestProgressFailureOnlyWarns(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var warnings bytes.Buffer
	Progress{Path: filepath.Join(blocker, "progress.json"), Now: time.Now, Warnings: &warnings}.Write("finishing", "done")
	if !strings.Contains(warnings.String(), "could not publish update progress") {
		t.Fatalf("warnings = %q", warnings.String())
	}
}

func TestProgressFromEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	t.Setenv(ProgressPathVariable, path)
	FromEnvironment().Write("host-convergence", "Converging")
	if !strings.Contains(read(t, path), `"phase":"host-convergence"`) {
		t.Fatal("the launcher's progress path was not used")
	}
}

func TestMaintenanceMarkerMatchesTheServerContract(t *testing.T) {
	marker := Maintenance{Path: filepath.Join(t.TempDir(), "self-update", "maintenance.json")}
	if err := marker.Hold(4242, testTime); err != nil {
		t.Fatal(err)
	}
	if got := read(t, marker.Path); got != "{\"pid\":4242,\"startedAt\":1700000000}\n" {
		t.Fatalf("marker = %q", got)
	}
	assertMode(t, marker.Path, 0o600)
	if err := marker.Release(); err != nil {
		t.Fatal(err)
	}
	if err := marker.Release(); err != nil {
		t.Fatalf("releasing a released marker: %v", err)
	}
	if _, err := os.Stat(marker.Path); !os.IsNotExist(err) {
		t.Fatal("marker survived Release")
	}
}

// read returns a file's content.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// assertMode fails unless path has mode.
func assertMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != mode {
		t.Fatalf("%s mode = %v, want %v", path, info.Mode().Perm(), mode)
	}
}
