package tests

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/storage"
)

// installationIDPattern is a stored installation ID: 16 random bytes in
// lowercase hex.
var installationIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// telemetryPath is a version telemetry file in dataDir.
func telemetryPath(dataDir, name string) string {
	return filepath.Join(dataDir, server.TelemetryDir, name)
}

// writeTelemetryFile writes content at a version telemetry file in dataDir.
func writeTelemetryFile(t *testing.T, dataDir, name, content string) {
	t.Helper()
	path := telemetryPath(dataDir, name)
	if err := os.MkdirAll(filepath.Dir(path), corestorage.DirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), corestorage.FileMode); err != nil {
		t.Fatal(err)
	}
}

// danglingDataDir is a data folder that is a link to nowhere, so nothing
// can be created in it.
func danglingDataDir(t *testing.T) string {
	t.Helper()
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), dataDir); err != nil {
		t.Fatal(err)
	}
	return dataDir
}

func TestInstallationIDPersistsAcrossStoreInstances(t *testing.T) {
	dataDir := t.TempDir()
	first := storage.NewTelemetryStore(dataDir)
	firstID, err := first.InstallationID()
	if err != nil {
		t.Fatal(err)
	}
	if !installationIDPattern.MatchString(firstID) {
		t.Fatalf("installation ID = %q, want 32 lowercase hex characters", firstID)
	}
	path := telemetryPath(dataDir, "installation-id")
	assertPrivateFile(t, path)

	secondID, err := storage.NewTelemetryStore(dataDir).InstallationID()
	if err != nil {
		t.Fatal(err)
	}
	if secondID != firstID {
		t.Fatalf("installation IDs = %q, %q; want the stored one reused", firstID, secondID)
	}

	// A store reads the file once and keeps the ID for its lifetime.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if again, err := first.InstallationID(); err != nil || again != firstID {
		t.Fatalf("installation ID = %q, %v; want the one already read", again, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the ID was written again: %v", err)
	}
}

func TestInstallationIDReplacesInvalidFile(t *testing.T) {
	for _, existing := range []string{"abc123", strings.Repeat("G", 32), strings.Repeat("AB", 16)} {
		t.Run(existing, func(t *testing.T) {
			dataDir := t.TempDir()
			writeTelemetryFile(t, dataDir, "installation-id", existing)

			got, err := storage.NewTelemetryStore(dataDir).InstallationID()
			if err != nil {
				t.Fatal(err)
			}
			if !installationIDPattern.MatchString(got) {
				t.Fatalf("installation ID = %q, want a new valid one", got)
			}
			raw, err := os.ReadFile(telemetryPath(dataDir, "installation-id"))
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != got {
				t.Fatalf("persisted installation ID = %q, want %q", raw, got)
			}
			assertPrivateFile(t, telemetryPath(dataDir, "installation-id"))
		})
	}
}

func TestInstallationIDReportsDiskFailures(t *testing.T) {
	t.Run("unreadable", func(t *testing.T) {
		dataDir := t.TempDir()
		obstruct(t, telemetryPath(dataDir, "installation-id"))
		id, err := storage.NewTelemetryStore(dataDir).InstallationID()
		if err == nil || errors.Is(err, server.ErrInvalidInstallationID) || id != "" {
			t.Fatalf("installation ID = %q, %v; want the read error", id, err)
		}
	})
	t.Run("folder cannot be created", func(t *testing.T) {
		id, err := storage.NewTelemetryStore(danglingDataDir(t)).InstallationID()
		if err == nil || id != "" {
			t.Fatalf("installation ID = %q, %v; want an error", id, err)
		}
	})
}

func TestAttemptPersistsAcrossStoreInstances(t *testing.T) {
	dataDir := t.TempDir()
	want := service.ReportAttempt{
		Version: "0.21.0",
		At:      time.Date(2026, time.September, 27, 12, 0, 0, 0, time.UTC),
	}
	if err := storage.NewTelemetryStore(dataDir).SaveAttempt(want); err != nil {
		t.Fatal(err)
	}

	got, found, err := storage.NewTelemetryStore(dataDir).LastAttempt()
	if err != nil {
		t.Fatal(err)
	}
	if !found || got.Version != want.Version || !got.At.Equal(want.At) {
		t.Fatalf("attempt = %+v, found = %t; want %+v", got, found, want)
	}
	path := telemetryPath(dataDir, "version-report-state.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if wantJSON := `{"version":"0.21.0","lastAttemptUnix":1790510400}`; string(raw) != wantJSON {
		t.Fatalf("stored attempt = %s, want %s", raw, wantJSON)
	}
	assertPrivateFile(t, path)
}

func TestNoAttemptBeforeTheFirstReport(t *testing.T) {
	got, found, err := storage.NewTelemetryStore(t.TempDir()).LastAttempt()
	if err != nil || found || got != (service.ReportAttempt{}) {
		t.Fatalf("attempt = %+v, found = %t, err = %v; want none", got, found, err)
	}
}

func TestMalformedAttemptIsTreatedAsMissing(t *testing.T) {
	for _, content := range []string{`{"version":""}`, `not json`, `{"version":"0.21.0","lastAttemptUnix":0}`} {
		dataDir := t.TempDir()
		writeTelemetryFile(t, dataDir, "version-report-state.json", content)

		got, found, err := storage.NewTelemetryStore(dataDir).LastAttempt()
		if err != nil {
			t.Fatal(err)
		}
		if found || got != (service.ReportAttempt{}) {
			t.Fatalf("%s: attempt = %+v, found = %t; want missing", content, got, found)
		}
	}
}

func TestAttemptReportsDiskFailures(t *testing.T) {
	t.Run("unreadable", func(t *testing.T) {
		dataDir := t.TempDir()
		obstruct(t, telemetryPath(dataDir, "version-report-state.json"))
		if _, found, err := storage.NewTelemetryStore(dataDir).LastAttempt(); err == nil || found {
			t.Fatalf("found = %t, err = %v; want the read error", found, err)
		}
	})
	t.Run("not replaceable", func(t *testing.T) {
		dataDir := t.TempDir()
		obstruct(t, telemetryPath(dataDir, "version-report-state.json"))
		if err := storage.NewTelemetryStore(dataDir).SaveAttempt(service.ReportAttempt{Version: "0.21.0", At: time.Now()}); err == nil {
			t.Fatal("saving over a folder succeeded")
		}
	})
	t.Run("folder cannot be created", func(t *testing.T) {
		if err := storage.NewTelemetryStore(danglingDataDir(t)).SaveAttempt(service.ReportAttempt{Version: "0.21.0", At: time.Now()}); err == nil {
			t.Fatal("saving into a missing data folder succeeded")
		}
	})
}

// assertPrivateFile fails unless path has the private file mode.
func assertPrivateFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != corestorage.FileMode {
		t.Fatalf("%s mode = %o, want %o", path, got, corestorage.FileMode)
	}
}
