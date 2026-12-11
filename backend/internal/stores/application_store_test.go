package stores

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// The upgrade command opens only the installed-applications store, and it has
// to read and write the same files the server does.
func TestNewApplicationStoreOpensTheServersInstanceFiles(t *testing.T) {
	dataDir := t.TempDir()
	store, err := NewApplicationStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	instance := applicationsservice.Instance{ID: "abc", ApplicationID: "db", Scope: "project", ProjectID: "p1"}
	if err := store.Put(context.Background(), instance); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "applications", "projects", "p1.json")); err != nil {
		t.Fatalf("instance file: %v", err)
	}
	got, ok, err := store.Get(context.Background(), "abc")
	if err != nil || !ok || got.ApplicationID != "db" {
		t.Fatalf("get = %+v, %v, %v", got, ok, err)
	}
}

// A data directory that cannot hold the store is reported, not handed back
// as a store that fails later.
func TestNewApplicationStoreReportsAnUnusableDataDir(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewApplicationStore(file)
	if err == nil || store != nil {
		t.Fatalf("store = %v, err = %v; want nil store and an error", store, err)
	}
}
