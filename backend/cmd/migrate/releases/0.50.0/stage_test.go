package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/migrate/releases/0.50.0/ownership"
	"github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

type pendingRunner struct {
	lxd.Runner
	calls [][]string
	err   error
}

func (r *pendingRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, args)
	return "", r.err
}

func TestDeferredOwnership(t *testing.T) {
	ctx, data := t.Context(), t.TempDir()
	staged := filepath.Join(data, "stage")
	inst := applications.Instance{
		ID: "first", ProjectID: "demo", Scope: applications.ScopeProject,
		ApplicationID: "scheduled-tasks", ApplicationVersion: "5", Status: applications.StatusStopped,
		Env: map[string]string{"value": "never-copy"},
	}
	original, err := json.Marshal(map[string]applications.Instance{inst.ID: inst})
	check(t, err)
	source := filepath.Join(data, "applications/projects/demo.json")
	put(t, source, string(original))
	// The installed release can be older than the source package on disk.
	check(t, stageOwnership(ctx, data, staged, []legacyPackage{{"scheduled-tasks", "1.0.0"}}))
	raw, err := os.ReadFile(source)
	check(t, err)
	if string(raw) != string(original) {
		t.Fatal("changed instance data")
	}
	files, err := filepath.Glob(filepath.Join(staged, "pending-ownership", "*.json"))
	check(t, err)
	if len(files) != 1 {
		t.Fatalf("expected one record, got %v", files)
	}
	raw, err = os.ReadFile(files[0])
	check(t, err)
	if strings.Contains(string(raw), "never-copy") {
		t.Fatal("copied instance settings")
	}
	runner := &pendingRunner{err: errors.New("conflict")}
	apply := ownership.Pending(data, runner)
	inst.ContainerName = "replacement"
	check(t, apply(ctx, inst)) // nothing visible until the package exchange
	check(t, os.Rename(staged, filepath.Join(data, applications.PackageStoreDir)))
	other := inst
	other.ID = "second"
	check(t, apply(ctx, other))
	other = inst
	other.ApplicationVersion = "6"
	check(t, apply(ctx, other))
	if err := apply(ctx, inst); !errors.Is(err, runner.err) {
		t.Fatalf("lost conflict: %v", err)
	}
	runner.err = nil
	check(t, apply(ctx, inst))
	check(t, apply(ctx, inst))
	if len(runner.calls) != 2 || runner.calls[0][1] != "replacement" {
		t.Fatalf("expected one failure and one retry, got %d calls", len(runner.calls))
	}
}

func TestPendingInventoryRequiresMatchingBuild(t *testing.T) {
	inst := applications.Instance{ApplicationID: "terminal", ApplicationVersion: "4", Scope: applications.ScopeGlobal, ContainerBuildVersion: "unrelated"}
	if len(instanceFiles(inst)) != 0 {
		t.Fatal("accepted different command build")
	}
	inst.ContainerBuildVersion = "4+74ecba5cae07ea15"
	if files := instanceFiles(inst); len(files) != 1 || files[0].Name != "remote-terminal" || len(files[0].SHA256) != 64 {
		t.Fatal(files)
	}
	inst.ApplicationVersion = "unpublished"
	if len(instanceFiles(inst)) != 0 {
		t.Fatal("accepted unknown release")
	}
}
