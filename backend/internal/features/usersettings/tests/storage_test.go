package tests

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/storage"
)

func TestStoreRoundTripUsesHashedFilename(t *testing.T) {
	dataDir := t.TempDir()
	store, err := storage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	settings := service.DefaultSettings()
	settings.Appearance.Theme = usersettings.ThemeLight
	settings.Chat.AccountID = "codex-work"
	settings.UpdatedAt = 123

	key := usersettings.Key("sub:google-user-123")
	if _, err := store.Save(context.Background(), key, settings); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if got.Appearance.Theme != usersettings.ThemeLight ||
		got.Chat.AccountID != "codex-work" || got.UpdatedAt != 123 {
		t.Fatalf("unexpected settings: %+v", got)
	}

	// Settings live in DATA_DIR/user-settings, as the feature README documents.
	settingsDir := filepath.Join(dataDir, "user-settings")
	entries, err := os.ReadDir(settingsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one settings file, got %d", len(entries))
	}
	name := entries[0].Name()
	if !strings.HasPrefix(name, "sha256-") || !strings.HasSuffix(name, ".json") {
		t.Fatalf("settings file is not hashed: %s", name)
	}
	if strings.Contains(name, "google-user-123") {
		t.Fatalf("settings filename leaked the identity: %s", name)
	}
	if _, err := os.Stat(filepath.Join(settingsDir, name)); err != nil {
		t.Fatal(err)
	}
}

func TestStoreMissingSettings(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Get(context.Background(), usersettings.Key("sub:missing"))
	if err != usersettings.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
