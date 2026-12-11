package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeCatalog writes files, keyed by slash path, under a new catalog
// directory and returns it.
func writeCatalog(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestValidCatalogPasses(t *testing.T) {
	dir := writeCatalog(t, map[string]string{
		"applications/example/application.json": `{"name": "Example", "version": "1", "scopes": ["project"]}`,
		"applications/example/infra/install.sh": "#!/usr/bin/env bash\ntrue\n",
	})
	var stderr bytes.Buffer
	if code := run([]string{dir}, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want nothing", stderr.String())
	}
}

func TestRejectedApplicationFailsWithTheLoaderError(t *testing.T) {
	dir := writeCatalog(t, map[string]string{
		"applications/example/application.json": `{"name": "Example", "scopes": ["project"]}`,
		"applications/example/infra/install.sh": "#!/usr/bin/env bash\ntrue\n",
	})
	var stderr bytes.Buffer
	if code := run([]string{dir}, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "version") {
		t.Fatalf("stderr = %q, want the loader's missing-version error", stderr.String())
	}
}

func TestDirectoryWithoutApplicationsFails(t *testing.T) {
	for name, dir := range map[string]string{
		"empty":   t.TempDir(),
		"missing": filepath.Join(t.TempDir(), "nope"),
	} {
		var stderr bytes.Buffer
		if code := run([]string{dir}, &stderr); code != 1 {
			t.Fatalf("%s: exit %d, want 1", name, code)
		}
		if !strings.Contains(stderr.String(), "no applications/ directory") {
			t.Fatalf("%s: stderr = %q", name, stderr.String())
		}
	}
}

func TestWrongArgumentCountIsAUsageError(t *testing.T) {
	for _, args := range [][]string{nil, {"a", "b"}} {
		var stderr bytes.Buffer
		if code := run(args, &stderr); code != 2 {
			t.Fatalf("%q: exit %d, want 2", args, code)
		}
		if !strings.Contains(stderr.String(), "usage:") {
			t.Fatalf("%q: stderr = %q", args, stderr.String())
		}
	}
}
