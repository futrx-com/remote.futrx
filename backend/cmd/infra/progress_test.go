package main

import (
	"path/filepath"
	"testing"
	"time"
)

// testTime is a fixed clock reading.
var testTime = time.Unix(1700000000, 0)

func TestProgressMatchesTheShellFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update", "progress.json")
	writer := progressWriter{path: path, now: func() time.Time { return testTime }}
	writer.Write("application-build", "Building \"the\" update\n")
	want := "{\"phase\":\"application-build\",\"message\":\"Building \\\"the\\\" update\\n\",\"updatedAt\":1700000000}\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("progress = %q, want %q", got, want)
	}
}

func TestProgressWithoutAPathIsANoOp(t *testing.T) {
	progressWriter{now: time.Now}.Write("finishing", "done")
}
