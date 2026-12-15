package gotool

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

func TestModuleCommands(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("go")
	module := NewModule(runner, "/opt/remote.futrx/backend")
	ctx := context.Background()
	if err := module.Build(ctx, "./cmd/remote", "/tmp/remote", BuildOptions{Trimpath: true, LDFlags: "-s -w -X main.buildVersion=1.2.3"}); err != nil {
		t.Fatal(err)
	}
	if err := module.Build(ctx, "./cmd/migrate", "/tmp/migrate", BuildOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := module.Run(ctx, "./cmd/upgrade-workspaces", []string{"--dry-run"}, "DATA_DIR=/data"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"go build -trimpath -ldflags=-s -w -X main.buildVersion=1.2.3 -o /tmp/remote ./cmd/remote",
		"go build -o /tmp/migrate ./cmd/migrate",
		"go run ./cmd/upgrade-workspaces --dry-run",
	}
	if !slices.Equal(runner.Calls(), want) {
		t.Fatalf("calls = %q, want %q", runner.Calls(), want)
	}
	for _, command := range runner.Commands() {
		if command.Dir != module.Dir {
			t.Errorf("%s ran in %q", command, command.Dir)
		}
	}
	if env := runner.Commands()[2].Env; !slices.Equal(env, []string{"DATA_DIR=/data"}) {
		t.Errorf("run env = %q", env)
	}
}

func TestCheckoutVersions(t *testing.T) {
	checkout := t.TempDir()
	path := filepath.Join(checkout, "infra", "versions.env")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# pins\n\nNODE_MAJOR=24\nGO_VERSION=\"1.25.13\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	versions, err := CheckoutVersions(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := versions.Go(); err != nil || got != "1.25.13" {
		t.Fatalf("Go() = %q, %v", got, err)
	}
	if got, ok := versions.Get("NODE_MAJOR"); !ok || got != "24" {
		t.Fatalf("NODE_MAJOR = %q, %v", got, ok)
	}

	if err := os.WriteFile(path, []byte("NODE_MAJOR=24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	versions, _ = CheckoutVersions(checkout)
	if _, err := versions.Go(); err == nil {
		t.Fatal("a manifest without GO_VERSION was accepted")
	}
	if _, err := CheckoutVersions(t.TempDir()); err == nil {
		t.Fatal("a missing manifest was accepted")
	}
}

func TestRealManifestPinsGo(t *testing.T) {
	versions, err := CheckoutVersions(filepath.Join("..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := versions.Go(); err != nil {
		t.Fatal(err)
	}
}
