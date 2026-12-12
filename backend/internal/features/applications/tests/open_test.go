package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
)

// The server and the workspace upgrade both open the installed copies through
// Open, so it has to read the files the store writes.
func TestOpenReadsTheInstalledCopiesInTheDataDir(t *testing.T) {
	dataDir := t.TempDir()
	store, err := storage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	instance := applications.Instance{ID: "abc", ApplicationID: "db", Scope: "project", ProjectID: "p1"}
	if err := store.Put(context.Background(), instance); err != nil {
		t.Fatal(err)
	}

	svc, err := service.Open(dataDir, svcMapRegistry{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	views, err := svc.ListProject(context.Background(), "p1")
	if err != nil || len(views) != 1 {
		t.Fatalf("ListProject = %+v, %v; want the one installed copy", views, err)
	}
}

// A data directory that cannot hold the store is reported, not handed back
// as a service that fails later.
func TestOpenReportsAnUnusableDataDir(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := service.Open(file, svcMapRegistry{}, nil, nil, nil)
	if err == nil || svc != nil {
		t.Fatalf("service = %v, err = %v; want nil service and an error", svc, err)
	}
}
