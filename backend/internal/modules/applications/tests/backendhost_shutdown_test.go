package tests

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// These tests cover a server restart: Shutdown must leave no backend running
// and launch none afterwards, and StopLeftovers must clear the backends a
// server that died without Shutdown left behind, and nothing else.

const backendProcessFixtureEnv = "REMOTE_TEST_BACKEND_PROCESS"

// TestBackendProcessFixture is the child process used by the cleanup tests.
func TestBackendProcessFixture(t *testing.T) {
	if os.Getenv(backendProcessFixtureEnv) != "1" {
		t.Skip("only used as a subprocess")
	}
	time.Sleep(5 * time.Minute)
}

// hostCopyProcessFixture installs the test binary at a backend path.
func hostCopyProcessFixture(t *testing.T, path string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

// hostStartGrandchild runs path under a separate parent. Keep the shell alive
// so the process stays in the test's process tree on runners that restrict
// access to /proc entries for orphaned processes.
func hostStartGrandchild(t *testing.T, path string) int {
	t.Helper()
	parent := exec.Command("sh", "-c", `"$0" -test.run '^TestBackendProcessFixture$' >/dev/null 2>&1 & child=$!; echo "$child"; wait "$child"`, path)
	parent.Env = append(os.Environ(), backendProcessFixtureEnv+"=1")
	stdout, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatalf("start %s: %v", path, err)
	}
	t.Cleanup(func() {
		_ = parent.Process.Kill()
		_ = parent.Wait()
	})
	out, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("read pid of %s: %v", path, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		t.Fatalf("read pid of %s from %q: %v", path, out, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	hostWaitExecutable(t, pid, path)
	return pid
}

// hostWaitExecutable waits until pid is running path, which it is only once
// the shell's fork has finished exec.
func hostWaitExecutable(t *testing.T, pid int, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if executable, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid)); err == nil && executable == path {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("process %d never ran %s", pid, path)
}

// hostProcessRunning reports whether pid exists and has not exited. Unlike
// hostProcessAlive it counts a zombie waiting to be reaped as gone, because a
// re-parented process is reaped by whoever adopted it, not by this test.
func hostProcessRunning(pid int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	end := bytes.LastIndexByte(stat, ')')
	if end < 0 {
		return false
	}
	fields := strings.Fields(string(stat[end+1:]))
	return len(fields) > 0 && fields[0] != "Z" && fields[0] != "X"
}

// hostWaitStopped waits for pid to stop running, reporting whether it did.
func hostWaitStopped(pid int, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if !hostProcessRunning(pid) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func TestStopLeftoversStopsOnlyBackendsAPreviousServerLeft(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("leftover backends are found through /proc")
	}
	root := t.TempDir()
	host := backendhost.NewDevelopment(root, hostCatalogOf(nil), backendhost.Options{})

	// A previous server's backend: its binary is in the host's bin folder and
	// this process is not its parent.
	leftoverPath := filepath.Join(root, "bin", "leftover-0123456789ab")
	hostCopyProcessFixture(t, leftoverPath)
	leftover := hostStartGrandchild(t, leftoverPath)

	// The same kind of process outside the bin folder is not a backend.
	outsiderPath := filepath.Join(t.TempDir(), "outsider")
	hostCopyProcessFixture(t, outsiderPath)
	outsider := hostStartGrandchild(t, outsiderPath)

	// A backend this process started itself is its own, not a leftover.
	own := exec.Command(leftoverPath, "-test.run", "^TestBackendProcessFixture$")
	own.Env = append(os.Environ(), backendProcessFixtureEnv+"=1")
	if err := own.Start(); err != nil {
		t.Fatalf("start own child: %v", err)
	}
	t.Cleanup(func() {
		_ = own.Process.Kill()
		_ = own.Wait()
	})
	hostWaitExecutable(t, own.Process.Pid, leftoverPath)

	if stopped := host.StopLeftovers(); stopped != 1 {
		t.Fatalf("StopLeftovers stopped %d processes, want 1", stopped)
	}
	if !hostWaitStopped(leftover, 5*time.Second) {
		t.Errorf("leftover backend %d is still running", leftover)
	}
	if !hostProcessRunning(outsider) {
		t.Errorf("StopLeftovers stopped %d, which runs a binary outside the bin folder", outsider)
	}
	if !hostProcessRunning(own.Process.Pid) {
		t.Errorf("StopLeftovers stopped %d, a backend this process started", own.Process.Pid)
	}
}

// A binary the builder has replaced since the leftover started reads as
// "<path> (deleted)" in /proc, which is how most leftovers look after an
// update; it is still a leftover.
func TestStopLeftoversStopsBackendsWhoseBinaryWasDeleted(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("leftover backends are found through /proc")
	}
	root := t.TempDir()
	host := backendhost.NewDevelopment(root, hostCatalogOf(nil), backendhost.Options{})
	path := filepath.Join(root, "bin", "replaced-0123456789ab")
	hostCopyProcessFixture(t, path)
	leftover := hostStartGrandchild(t, path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	if stopped := host.StopLeftovers(); stopped != 1 {
		t.Fatalf("StopLeftovers stopped %d processes, want 1", stopped)
	}
	if !hostWaitStopped(leftover, 5*time.Second) {
		t.Errorf("leftover backend %d is still running", leftover)
	}
}

func TestStopLeftoversWithNothingLeftStopsNothing(t *testing.T) {
	host := backendhost.NewDevelopment(t.TempDir(), hostCatalogOf(nil), backendhost.Options{})
	if stopped := host.StopLeftovers(); stopped != 0 {
		t.Fatalf("StopLeftovers stopped %d processes on a fresh root, want 0", stopped)
	}
}

// After Shutdown nothing may start a backend again: not a request, not an
// event, and not the background restorer, which calls the same Ensure.
func TestHostLaunchesNothingAfterShutdown(t *testing.T) {
	host := backendhost.NewDevelopment(t.TempDir(), hostCatalogOf(nil), backendhost.Options{})
	host.Shutdown()
	spec := hostInstance("test-application", "instance-after-shutdown")
	ctx := context.Background()

	if _, err := host.Ensure(ctx, spec); !errors.Is(err, applications.ErrBackendHostClosed) {
		t.Errorf("Ensure after Shutdown = %v, want ErrBackendHostClosed", err)
	}
	if _, err := host.Call(ctx, spec, api.Request{Path: "pid"}); !errors.Is(err, applications.ErrBackendHostClosed) {
		t.Errorf("Call after Shutdown = %v, want ErrBackendHostClosed", err)
	}
	if err := host.Notify(ctx, spec, api.Event{}); !errors.Is(err, applications.ErrBackendHostClosed) {
		t.Errorf("Notify after Shutdown = %v, want ErrBackendHostClosed", err)
	}
}
