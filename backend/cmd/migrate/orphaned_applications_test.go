package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveOrphanedProjectApplications(t *testing.T) {
	dir := t.TempDir()
	runner := func(target string) error {
		t.Helper()
		r, err := newHostRunner(runHostScript, target, dir, false)
		if err != nil {
			t.Fatal(err)
		}
		return r.Apply(t.Context())
	}
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	assertFile := func(name, want string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("expected unchanged %s: %v", name, err)
		}
	}

	// Model an upgrade from 0.42.3, with the previous host migration complete.
	write("host-migrations/restore-marketplace-applications.done", "")
	const orphan = "applications/projects/abcd.json"
	const copies = `{"one":{"scope":"project","projectId":"abcd","applicationId":"file-manager","status":"error"},
		"two":{"scope":"project","projectId":"abcd","applicationId":"another-app","status":"running"}}`
	write(orphan, copies)
	if err := runner("0.42.3"); err != nil {
		t.Fatal(err)
	}
	assertFile(orphan, copies)
	if err := runner("0.43.0"); err == nil {
		t.Fatal("missing project registry accepted as evidence of deletion")
	}
	assertFile(orphan, copies)

	keep := map[string]string{
		"projects/aaaa/meta.json":             `{"id":"aaaa","status":"stopped"}`,
		"applications/projects/aaaa.json":     `{"one":{"scope":"project","projectId":"aaaa","applicationId":"file-manager","status":"error"}}`,
		"applications/projects/bbbb.json":     `{"one":{"scope":"project","projectId":"aaaa"}}`,
		"applications/global.json":            `{"one":{"scope":"global","applicationId":"another-app"}}`,
		"applications/data/one/saved.txt":     "application data",
		"app-packages/meta/file-manager.json": `{"id":"file-manager"}`,
	}
	for name, content := range keep {
		write(name, content)
	}
	// An empty project directory has no metadata and is absent from the project registry.
	if err := os.Mkdir(filepath.Join(dir, "projects", "abcd"), 0700); err != nil {
		t.Fatal(err)
	}
	const second = "applications/projects/cdef.json"
	write(second, `{"three":{"scope":"project","projectId":"cdef","applicationId":"third-app"}}`)
	if err := runner("0.43.0"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{orphan, second} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("expected %s removed: %v", name, err)
		}
	}
	for name, content := range keep {
		assertFile(name, content)
	}
	assertFile("host-migrations/remove-orphaned-project-applications.done", "")

	// Another update skips completed work. If the receipt was interrupted,
	// replaying the script over the already-cleaned records is harmless.
	write(orphan, copies)
	if err := runner("0.43.0"); err != nil {
		t.Fatal(err)
	}
	assertFile(orphan, copies)
	if err := os.Remove(filepath.Join(dir, "host-migrations/remove-orphaned-project-applications.done")); err != nil {
		t.Fatal(err)
	}
	if err := runner("0.43.0"); err != nil {
		t.Fatal(err)
	}
	assertFile("applications/global.json", keep["applications/global.json"])
}

func TestRemoveOrphanedProjectApplicationsFreshInstall(t *testing.T) {
	dir := t.TempDir()
	script, err := releases.ReadFile("releases/0.43.0/host.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := runHostScript(t.Context(), string(script), []string{"DATA_DIR=" + dir}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("fresh data directory changed: %v %v", entries, err)
	}
}
