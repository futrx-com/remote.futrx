package lxd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// idMaps writes the ID maps the shell suite used and returns their paths.
func idMaps(t *testing.T) (unprivileged, privileged, nested string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return write("unprivileged.map", "         0     100000      65536\n"),
		write("privileged.map", "         0          0 4294967295\n"),
		write("nested.map", "         0     100000      65536\n   1000000    1100000      65536\n")
}

// virt returns a runner reporting the given container type.
func virt(t *testing.T, kind string) *hosttest.Runner {
	runner := hosttest.New(t)
	runner.On("systemd-detect-virt --container").Return(kind + "\n")
	return runner
}

func TestUnprivilegedLXCHost(t *testing.T) {
	ctx := context.Background()
	unprivileged, privileged, _ := idMaps(t)
	if !UnprivilegedLXCHost(ctx, virt(t, "lxc"), unprivileged) {
		t.Fatal("unprivileged LXC was not detected")
	}
	if UnprivilegedLXCHost(ctx, virt(t, "lxc"), privileged) {
		t.Fatal("privileged LXC was detected as unprivileged")
	}
	if UnprivilegedLXCHost(ctx, virt(t, "kvm"), unprivileged) {
		t.Fatal("a non-LXC virtual machine was detected as LXC")
	}
	none := hosttest.New(t)
	none.On("systemd-detect-virt").Do(func(host.Command) (string, error) {
		return "none\n", &host.ExitError{Command: "systemd-detect-virt", Code: 1}
	})
	if UnprivilegedLXCHost(ctx, none, unprivileged) {
		t.Fatal("bare metal was detected as LXC")
	}
}

func TestNestedIDMapAvailable(t *testing.T) {
	unprivileged, _, nested := idMaps(t)
	if !NestedIDMapAvailable(nested, nested, 1000000, 65536) {
		t.Fatal("delegated nested LXD range was not detected")
	}
	if NestedIDMapAvailable(unprivileged, unprivileged, 1000000, 65536) {
		t.Fatal("missing nested LXD range was accepted")
	}
	if NestedIDMapAvailable(nested, filepath.Join(t.TempDir(), "missing"), 1000000, 65536) {
		t.Fatal("a missing GID map was accepted")
	}
}

// installer returns an Installer on the given runner and maps.
func installer(runner *hosttest.Runner, osID, uidMap string, out *bytes.Buffer) Installer {
	return Installer{
		Runner:    runner,
		Console:   host.Console{Out: out, Err: out},
		OSID:      osID,
		UIDMap:    uidMap,
		GIDMap:    uidMap,
		IDMapBase: 1000000,
		IDMapSize: 65536,
		Sleep:     func(time.Duration) {},
	}
}

func TestConvergeRefusesNestedHostWithoutIDMap(t *testing.T) {
	unprivileged, _, _ := idMaps(t)
	var out bytes.Buffer
	err := installer(virt(t, "lxc"), "debian", unprivileged, &out).Converge(context.Background())
	if !errors.Is(err, ErrNestedIDMapUnavailable) {
		t.Fatalf("Converge = %v", err)
	}
	for _, want := range []string{
		"This is an unprivileged LXC host without Remote's nested UID/GID allocation.",
		"user to host UID/GID 1000000. The outer Proxmox container must expose",
		"the full 65536-ID range beginning at 1000000 in both",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("message lacks %q:\n%s", want, out.String())
		}
	}
}

func TestConvergeNestedDebianUsesNativePackagesAndPinsIDMap(t *testing.T) {
	_, _, nested := idMaps(t)
	runner := virt(t, "lxc")
	runner.On("apt-get install -y -qq lxd lxd-client")
	runner.On("systemctl enable --now lxd.socket")
	runner.On("lxc network show lxdbr0").Fail(1, "not found")
	runner.On("lxd init --auto")
	runner.On("lxc profile set default security.idmap.base 1000000")
	runner.On("lxc version --format=csv").Return("5.0.2,5.0.2\n")
	var out bytes.Buffer
	if err := installer(runner, "debian", nested, &out).Converge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if runner.Ran("snap") {
		t.Fatal("nested Debian host used snap")
	}
	for _, want := range []string{"nested LXD uses unprivileged idmap 1000000-1065535", "lxd 5.0.2"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestConvergeInstallsSnapOnFreshHost(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	unprivileged, _, _ := idMaps(t)
	runner := virt(t, "none")
	runner.On("snap list lxd").Fail(1, "error: no matching snaps installed")
	runner.On("apt-get install -y -qq snapd")
	runner.On("systemctl enable --now snapd.socket")
	seeded := runner.On("snap wait system seed.loaded")
	runner.On("snap wait system seed.loaded").Fail(1, "not seeded").Once()
	runner.On("snap install snapd")
	runner.On("snap install lxd")
	runner.On("lxc network show lxdbr0").Fail(1, "not found")
	var initPath string
	runner.On("lxd init --auto").Do(func(host.Command) (string, error) {
		initPath = os.Getenv("PATH")
		return "", nil
	})
	runner.On("lxc version --format=csv").Fail(1, "unreachable")
	var out bytes.Buffer
	if err := installer(runner, "ubuntu", unprivileged, &out).Converge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if seeded.Times() != 1 {
		t.Fatalf("snap seed wait did not retry until seeded (%d successes)", seeded.Times())
	}
	if calls := runner.Calls(); !ranBefore(calls, "snap install snapd", "snap install lxd") {
		t.Fatalf("snapd was not refreshed before installing lxd:\n%s", strings.Join(calls, "\n"))
	}
	if initPath != "/snap/bin:/usr/bin" {
		t.Fatalf("PATH during lxd init = %q, want the snap's commands first", initPath)
	}
	if got := os.Getenv("PATH"); got != "/usr/bin" {
		t.Fatalf("PATH after Converge = %q; /snap/bin leaked ahead of the caller's PATH", got)
	}
	if runner.Ran("lxc profile") {
		t.Fatal("pinned the idmap on a non-nested host")
	}
	if !strings.Contains(out.String(), "lxd ok") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestConvergeIsQuietWhenInstalledAndInitialized(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	unprivileged, _, _ := idMaps(t)
	runner := virt(t, "none")
	runner.On("snap list lxd").Return("lxd 5.21.2\n")
	runner.On("lxc network show lxdbr0").Return("name: lxdbr0\n")
	runner.On("lxc version --format=csv").Return("5.21.2,5.21.2\n")
	var out bytes.Buffer
	if err := installer(runner, "ubuntu", unprivileged, &out).Converge(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"snap install", "lxd init", "apt-get"} {
		if runner.Ran(unwanted) {
			t.Errorf("ran %s on a converged host", unwanted)
		}
	}
	// An update converges LXD and then runs the workspace upgrade in the
	// same process; repeated convergence must not stack /snap/bin either.
	for range 2 {
		if err := installer(runner, "ubuntu", unprivileged, &out).Converge(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := os.Getenv("PATH"); got != "/usr/bin" {
		t.Fatalf("PATH after Converge = %q, want the caller's", got)
	}
}

// ranBefore reports whether a call starting with first ran, and ran before
// any call starting with second.
func ranBefore(calls []string, first, second string) bool {
	for _, call := range calls {
		if strings.HasPrefix(call, second) {
			return false
		}
		if strings.HasPrefix(call, first) {
			return true
		}
	}
	return false
}
