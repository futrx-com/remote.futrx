package tests

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/usersetup"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// usersetupRunTimeout is the deadline the provisioner puts on one setup run.
const usersetupRunTimeout = 15*time.Minute + 30*time.Second

// usersetupLocalRunner checks the LXD execution contract and runs the actual
// guest wrapper against isolated workspace/rootfs directories. No LXD is
// required.
type usersetupLocalRunner struct {
	t                 *testing.T
	workspace, rootfs string
	unavailable       bool
	err               error
}

// usersetupNewLocalRunner returns a runner with fresh workspace and rootfs
// directories.
func usersetupNewLocalRunner(t *testing.T) *usersetupLocalRunner {
	t.Helper()
	return &usersetupLocalRunner{t: t, workspace: t.TempDir(), rootfs: t.TempDir()}
}

func (r *usersetupLocalRunner) Available() bool { return !r.unavailable }

func (r *usersetupLocalRunner) Run(ctx context.Context, args ...string) (string, error) {
	if r.err != nil {
		return "transport failed", r.err
	}
	if !slices.Equal(args[:8], []string{"exec", "project-1", "--cwd", "/workspace", "--user", "0", "--group", "0"}) {
		r.t.Fatalf("unexpected execution context: %q", args[:8])
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > usersetupRunTimeout {
		r.t.Fatal("missing setup deadline")
	}
	env := os.Environ()
	i := 8
	for args[i] == "--env" {
		env = append(env, args[i+1])
		i += 2
	}
	if args[i] != "--" {
		r.t.Fatalf("unexpected arguments: %q", args[i:])
	}
	guest := slices.Clone(args[i+1:])
	if !slices.Equal(guest[:3], []string{"timeout", "--kill-after=5s", "15m"}) {
		r.t.Fatal("missing guest timeout")
	}
	guest[7] = filepath.Join(r.workspace, "setup.sh")
	guest[8] = filepath.Join(r.rootfs, "state", "user-setup.sha256")
	cmd := exec.CommandContext(ctx, guest[0], guest[1:]...)
	cmd.Dir, cmd.Env = r.workspace, env
	return corelxd.CaptureOutput(ctx, cmd)
}

func (r *usersetupLocalRunner) RunStdin(context.Context, io.Reader, ...string) (string, error) {
	panic("unexpected stdin execution")
}

// script writes the project's setup.sh with mode.
func (r *usersetupLocalRunner) script(text string, mode os.FileMode) {
	r.t.Helper()
	path := filepath.Join(r.workspace, "setup.sh")
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		r.t.Fatal(err)
	}
}

func TestUsersetupSkipsAbsentAndNonExecutableScripts(t *testing.T) {
	runner := usersetupNewLocalRunner(t)
	setup := usersetup.NewProvisioner(runner)
	if err := setup.Ensure(context.Background(), "project-1", nil); err != nil {
		t.Fatal(err)
	}
	runner.script("exit 99\n", 0600)
	if err := setup.Ensure(context.Background(), "project-1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(runner.rootfs, "state")); !os.IsNotExist(err) {
		t.Fatal("skipped setup created state")
	}
}

func TestUsersetupVerificationRejectsMissingOrDisabledScriptAndBypassesCache(t *testing.T) {
	runner := usersetupNewLocalRunner(t)
	setup := usersetup.NewProvisioner(runner)
	if err := setup.Verify(context.Background(), "project-1", nil); !errors.Is(err, project.ErrSetupFailed) {
		t.Fatalf("missing script verification=%v", err)
	}
	runner.script("echo run >> runs\n", 0700)
	if err := setup.Ensure(context.Background(), "project-1", nil); err != nil {
		t.Fatal(err)
	}
	if err := setup.Verify(context.Background(), "project-1", nil); err != nil {
		t.Fatal(err)
	}
	runs, _ := os.ReadFile(filepath.Join(runner.workspace, "runs"))
	if string(runs) != "run\nrun\n" {
		t.Fatalf("verification trusted old success marker: %q", runs)
	}
	runner.script("echo run >> runs\n", 0600)
	if err := setup.Verify(context.Background(), "project-1", nil); !errors.Is(err, project.ErrSetupFailed) {
		t.Fatalf("disabled script verification=%v", err)
	}
}

func TestUsersetupUsesWorkspaceAndSecretsAndSkipsCompletedRevision(t *testing.T) {
	runner := usersetupNewLocalRunner(t)
	runner.script("set -eu\ncat requirements.txt > result\nprintf '%s' \"$SETUP_TEST_SECRET\" >> result\necho run >> runs\n", 0700)
	if err := os.WriteFile(filepath.Join(runner.workspace, "requirements.txt"), []byte("relative file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"SETUP_TEST_SECRET": "dummy-token\nsecond-line"}
	setup := usersetup.NewProvisioner(runner)
	for range 2 {
		if err := setup.Ensure(context.Background(), "project-1", env); err != nil {
			t.Fatal(err)
		}
	}
	result, _ := os.ReadFile(filepath.Join(runner.workspace, "result"))
	if string(result) != "relative file\n"+env["SETUP_TEST_SECRET"] {
		t.Fatalf("result = %q", result)
	}
	runs, _ := os.ReadFile(filepath.Join(runner.workspace, "runs"))
	if string(runs) != "run\n" {
		t.Fatalf("successful setup reran: %q", runs)
	}
	// A new rootfs loses the marker but retains the workspace.
	runner.rootfs = t.TempDir()
	if err := setup.Ensure(context.Background(), "project-1", env); err != nil {
		t.Fatal(err)
	}
	runs, _ = os.ReadFile(filepath.Join(runner.workspace, "runs"))
	if string(runs) != "run\nrun\n" {
		t.Fatalf("replacement did not restore tools: %q", runs)
	}
}

func TestUsersetupFailureRetriesSameScriptAndChangedScriptReplays(t *testing.T) {
	runner := usersetupNewLocalRunner(t)
	runner.script("set -eu\ntest -f ready\necho restored >> runs\n", 0700)
	setup := usersetup.NewProvisioner(runner)
	if err := setup.Ensure(context.Background(), "project-1", nil); err == nil {
		t.Fatal("failure was hidden")
	}
	if _, err := os.Stat(filepath.Join(runner.rootfs, "state", "user-setup.sha256")); !os.IsNotExist(err) {
		t.Fatal("failure recorded success")
	}
	if err := os.WriteFile(filepath.Join(runner.workspace, "ready"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := setup.Ensure(context.Background(), "project-1", nil); err != nil {
		t.Fatal(err)
	}
	runner.script("echo updated >> runs\n", 0700)
	if err := setup.Ensure(context.Background(), "project-1", nil); err != nil {
		t.Fatal(err)
	}
	runs, _ := os.ReadFile(filepath.Join(runner.workspace, "runs"))
	if string(runs) != "restored\nupdated\n" {
		t.Fatalf("retry/revision replay failed: %q", runs)
	}
}

func TestUsersetupConcurrentAttemptsExecuteOnce(t *testing.T) {
	runner := usersetupNewLocalRunner(t)
	runner.script("sleep 0.05\necho run >> runs\n", 0700)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			if err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	runs, _ := os.ReadFile(filepath.Join(runner.workspace, "runs"))
	if string(runs) != "run\n" {
		t.Fatalf("concurrent setup ran more than once: %q", runs)
	}
}

func TestUsersetupStopsAtUnhandledCommandFailure(t *testing.T) {
	runner := usersetupNewLocalRunner(t)
	runner.script("false\necho incorrect-success > result\n", 0700)
	if err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil); err == nil {
		t.Fatal("earlier command failure was hidden by a later successful command")
	}
	if _, err := os.Stat(filepath.Join(runner.workspace, "result")); !os.IsNotExist(err) {
		t.Fatal("script continued after failure")
	}
}

func TestUsersetupReportsTransportFailuresAndCancellation(t *testing.T) {
	for _, cause := range []error{context.DeadlineExceeded, context.Canceled, errors.New("LXD unavailable")} {
		runner := usersetupNewLocalRunner(t)
		runner.err = cause
		if err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil); !errors.Is(err, cause) || errors.Is(err, project.ErrSetupFailed) {
			t.Fatalf("error = %v, want %v", err, cause)
		}
	}
	runner := usersetupNewLocalRunner(t)
	runner.unavailable = true
	if err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil); !errors.Is(err, corelxd.ErrUnavailable) {
		t.Fatalf("unavailable error = %v", err)
	}
}

func TestUsersetupClassifiesOnlyGuestScriptFailures(t *testing.T) {
	t.Run("script failure", func(t *testing.T) {
		runner := usersetupNewLocalRunner(t)
		runner.script("echo missing-project-dependency\nexit 1\n", 0700)
		err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil)
		if !errors.Is(err, project.ErrSetupFailed) || !strings.Contains(err.Error(), "missing-project-dependency") {
			t.Fatalf("script error = %v", err)
		}
	})
	t.Run("LXD exit status", func(t *testing.T) {
		runner := usersetupNewLocalRunner(t)
		runner.err = exec.Command("bash", "-c", "exit 1").Run()
		err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil)
		if err == nil || errors.Is(err, project.ErrSetupFailed) {
			t.Fatalf("runtime error became a setup warning: %v", err)
		}
	})
	t.Run("marker failure", func(t *testing.T) {
		runner := usersetupNewLocalRunner(t)
		runner.script("true\n", 0700)
		if err := os.WriteFile(filepath.Join(runner.rootfs, "state"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil)
		if err == nil || errors.Is(err, project.ErrSetupFailed) {
			t.Fatalf("marker error became a setup warning: %v", err)
		}
	})
}

func TestUsersetupFailureOutputIsBoundedAndSecretsAreRedacted(t *testing.T) {
	runner := usersetupNewLocalRunner(t)
	runner.script("printf '%s' \"$SETUP_TEST_SECRET\"\nexit 1\n", 0700)
	env := map[string]string{"SETUP_TEST_SECRET": "dummy-private-token"}
	err := usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", env)
	if err == nil || strings.Contains(err.Error(), env["SETUP_TEST_SECRET"]) || !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("unsafe failure: %v", err)
	}
	runner.script("echo failed on line 3\nexit 1\n", 0700)
	err = usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", map[string]string{"GIT_CONFIG_COUNT": "3"})
	if err == nil || !strings.Contains(err.Error(), "failed on line 3") {
		t.Fatalf("Git's count was treated as a secret: %v", err)
	}
	runner.script("head -c 1048576 /dev/zero | tr '\\000' x\nprintf LAST_ERROR\nexit 1\n", 0700)
	err = usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", nil)
	if err == nil || len(err.Error()) > 4500 || !strings.Contains(err.Error(), "LAST_ERROR") {
		t.Fatalf("unbounded/missing failure tail: %v", err)
	}
	// Output that fills the 64 KiB capture may start mid-secret, where
	// redaction cannot recognise it, so it is replaced by a notice. 19 secret
	// bytes then 65531 filler bytes leave the secret's "token" suffix at the
	// head of the capture.
	runner.script("printf '%s' \"$SETUP_TEST_SECRET\"\nhead -c 65531 /dev/zero | tr '\\000' x\nexit 1\n", 0700)
	err = usersetup.NewProvisioner(runner).Ensure(context.Background(), "project-1", env)
	if err == nil || !strings.Contains(err.Error(), "setup output exceeded the capture limit") || strings.Contains(err.Error(), "token") {
		t.Fatalf("truncated secret handling = %v", err)
	}
}
