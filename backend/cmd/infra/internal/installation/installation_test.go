package installation

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile creates a file and its parents.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationMovesTheLegacyInstallOnce(t *testing.T) {
	root := t.TempDir()
	canonical, legacy := filepath.Join(root, "remote.futrx"), filepath.Join(root, "remote.futrx.dev")
	writeFile(t, filepath.Join(legacy, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(legacy, "data", "state"), "preserved\n")
	var out bytes.Buffer
	migration := NewMigration(canonical, legacy, &out)

	moved, err := migration.Run()
	if err != nil || !moved {
		t.Fatalf("Run() = %v, %v; want a move", moved, err)
	}
	if data, _ := os.ReadFile(filepath.Join(canonical, "data", "state")); string(data) != "preserved\n" {
		t.Fatal("data was not preserved")
	}
	if target, _ := filepath.EvalSymlinks(legacy); target != canonical {
		t.Fatalf("legacy path resolves to %q, want %q", target, canonical)
	}
	if !strings.Contains(out.String(), "Migrating installation from "+legacy+" to "+canonical) {
		t.Fatalf("output = %q", out.String())
	}
	if moved, err := migration.Run(); err != nil || moved {
		t.Fatalf("second Run() = %v, %v; want a no-op", moved, err)
	}
}

func TestMigrationReplacesAnEmptyCanonicalDirectory(t *testing.T) {
	root := t.TempDir()
	canonical, legacy := filepath.Join(root, "new"), filepath.Join(root, "old")
	writeFile(t, filepath.Join(legacy, ".git", "HEAD"), "")
	if err := os.Mkdir(canonical, 0o755); err != nil {
		t.Fatal(err)
	}
	if moved, err := NewMigration(canonical, legacy, &bytes.Buffer{}).Run(); err != nil || !moved {
		t.Fatalf("Run() = %v, %v", moved, err)
	}
}

func TestMigrationRefusals(t *testing.T) {
	root := t.TempDir()
	both := func() (string, string) {
		canonical, legacy := filepath.Join(root, "both-new"), filepath.Join(root, "both-old")
		writeFile(t, filepath.Join(canonical, ".git", "HEAD"), "")
		writeFile(t, filepath.Join(legacy, ".git", "HEAD"), "")
		return canonical, legacy
	}
	notCheckout := func() (string, string) {
		legacy := filepath.Join(root, "plain-old")
		writeFile(t, filepath.Join(legacy, "file"), "")
		return filepath.Join(root, "plain-new"), legacy
	}
	strangeLink := func() (string, string) {
		legacy := filepath.Join(root, "link-old")
		if err := os.Symlink(root, legacy); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(root, "link-new"), legacy
	}
	for name, setup := range map[string]func() (string, string){
		"both installed":    both,
		"not a checkout":    notCheckout,
		"symlink elsewhere": strangeLink,
	} {
		canonical, legacy := setup()
		if moved, err := NewMigration(canonical, legacy, &bytes.Buffer{}).Run(); err == nil || moved {
			t.Errorf("%s: Run() = %v, %v; want a refusal", name, moved, err)
		}
	}
}

func TestMigrationRollsBackWhenTheLinkFails(t *testing.T) {
	root := t.TempDir()
	canonical, legacy := filepath.Join(root, "new"), filepath.Join(root, "old")
	writeFile(t, filepath.Join(legacy, ".git", "HEAD"), "")
	migration := NewMigration(canonical, legacy, &bytes.Buffer{})
	migration.symlink = func(string, string) error { return errors.New("injected") }
	if moved, err := migration.Run(); err == nil || moved {
		t.Fatalf("Run() = %v, %v; want a failure", moved, err)
	}
	if _, err := os.Stat(filepath.Join(legacy, ".git")); err != nil {
		t.Fatal("the installation was not rolled back to the legacy path")
	}
}

func TestHostnameFromUnits(t *testing.T) {
	dir := t.TempDir()
	canonical, legacy := filepath.Join(dir, "remote.futrx.service"), filepath.Join(dir, "remote.futrx.dev.service")
	writeFile(t, canonical, "[Service]\nEnvironment=DATA_DIR=/x\nEnvironment=BASE_URL=https://new.example.com\n")
	writeFile(t, legacy, "Environment=BASE_URL=https://old.example.com\n")
	if got, ok := HostnameFromUnits(canonical, legacy); !ok || got != "new.example.com" {
		t.Fatalf("hostname = %q, %v; want the canonical unit's", got, ok)
	}
	os.Remove(canonical)
	if got, ok := HostnameFromUnits(canonical, legacy); !ok || got != "old.example.com" {
		t.Fatalf("hostname = %q, %v; want the legacy unit's", got, ok)
	}
	os.Remove(legacy)
	if _, ok := HostnameFromUnits(canonical, legacy); ok {
		t.Fatal("found a hostname without units")
	}
}
