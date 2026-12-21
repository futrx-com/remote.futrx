package migration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

func TestHostRunSelectsTheTargetRelease(t *testing.T) {
	cases := map[string]string{
		"0.42.0":                 "--host --target-version=0.42.0",
		"v0.42.1":                "--host --target-version=0.42.1",
		"dev":                    "--host",
		"qa-0.41.1-0123456789ab": "--host",
		"qa-0123456789ab":        "--host",
	}
	for version, want := range cases {
		t.Run(version, func(t *testing.T) {
			source, data := t.TempDir(), t.TempDir()
			runner, migrate := fakeMigrateToolchain(t, source, 0)
			if err := (Host{Runner: runner}).Run(context.Background(), source, data, version, false); err != nil {
				t.Fatalf("Run: %v", err)
			}
			ran := migrate()
			if got := strings.Join(ran.Args, " "); got != want {
				t.Fatalf("ran %q, want %q", got, want)
			}
			if !containsEnv(ran.Env, "DATA_DIR="+data) || ran.Dir != filepath.Join(source, "backend") {
				t.Fatalf("migrate ran with env %v in %s", ran.Env, ran.Dir)
			}
			if _, err := os.Stat(filepath.Dir(ran.Name)); !os.IsNotExist(err) {
				t.Fatalf("build directory %s was not removed", filepath.Dir(ran.Name))
			}
		})
	}
}

func TestHostRunPassesOffline(t *testing.T) {
	source := t.TempDir()
	runner, migrate := fakeMigrateToolchain(t, source, 0)
	if err := (Host{Runner: runner}).Run(context.Background(), source, t.TempDir(), "0.42.0", true); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(migrate().Args, " "); got != "--host --offline --target-version=0.42.0" {
		t.Fatalf("ran %q", got)
	}
}

func TestHostRunReportsAFailedMigration(t *testing.T) {
	source := t.TempDir()
	runner, migrate := fakeMigrateToolchain(t, source, 3)
	if err := (Host{Runner: runner}).Run(context.Background(), source, t.TempDir(), "0.42.0", false); host.Exit(err) != 3 {
		t.Fatalf("err = %v, want exit 3", err)
	}
	if _, err := os.Stat(filepath.Dir(migrate().Name)); !os.IsNotExist(err) {
		t.Fatal("build directory was not removed after a failure")
	}
}

// fakeMigrateToolchain scripts `go build` of ./cmd/migrate in source/backend
// and the built command, which exits with status. The returned function
// yields the migrate invocation.
func fakeMigrateToolchain(t *testing.T, source string, status int) (*hosttest.Runner, func() host.Command) {
	t.Helper()
	runner := hosttest.New(t)
	var built string
	var ran host.Command
	runner.On("go build -o ").Do(func(c host.Command) (string, error) {
		if len(c.Args) != 4 || c.Args[3] != "./cmd/migrate" || c.Dir != filepath.Join(source, "backend") {
			t.Fatalf("unexpected build: %s in %s", c, c.Dir)
		}
		built = c.Args[2]
		return "", nil
	})
	runner.On("/").Do(func(c host.Command) (string, error) {
		if c.Name != built {
			t.Fatalf("ran %s, want the built %s", c.Name, built)
		}
		ran = c
		if status != 0 {
			return "", &host.ExitError{Command: c.String(), Code: status}
		}
		return "", nil
	})
	return runner, func() host.Command { return ran }
}

func containsEnv(env []string, entry string) bool {
	for _, e := range env {
		if e == entry {
			return true
		}
	}
	return false
}
