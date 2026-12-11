package tests

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
)

// Lines with a nonnegative end accepts only a transcript that stops exactly at
// end after a complete record.
func TestRuntimeLinesEnforcesImmutableNativeByteBoundary(t *testing.T) {
	for _, tc := range []struct {
		input string
		end   int64
		valid bool
	}{{"a\n", 2, true}, {"a", 2, false}, {"a", 1, false}} {
		path := filepath.Join(t.TempDir(), "transcript.jsonl")
		if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		err := (harnessruntime.Target{}).Lines(context.Background(), path, tc.end, func([]byte) (bool, error) { return false, nil })
		if (err == nil) != tc.valid {
			t.Fatalf("end %d, input %q: %v", tc.end, tc.input, err)
		}
	}
}

func TestRuntimeFollowWaitsForCompleteFreshJournalRecord(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	file, err := os.Create(filepath.Join(t.TempDir(), "journal"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	stale := "old\n"
	if _, err = file.WriteString(stale + "fre"); err != nil {
		t.Fatal(err)
	}
	write := time.AfterFunc(50*time.Millisecond, func() { _, _ = file.WriteString("sh\n") })
	defer write.Stop()
	err = (harnessruntime.Target{}).Follow(ctx, file.Name(), int64(len(stale)), func(line []byte) (bool, error) {
		if string(line) != "fresh\n" {
			return false, errors.New("read stale or incomplete record")
		}
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeContainerStreamRejectsEOFBeforeCheckpoint(t *testing.T) {
	target := harnessruntime.Target{Wrap: func(string, []string) (string, []string) { return "sh", []string{"-c", "printf 'partial'"} }}
	err := target.Follow(context.Background(), "/ignored", 0, func([]byte) (bool, error) { t.Fatal("visited partial record"); return true, nil })
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("early EOF: %v", err)
	}
}
