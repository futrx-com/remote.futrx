package lxd

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/systemd"
)

// Installer installs LXD, initializes its storage and bridge, and pins the
// nested idmap when the host is itself an unprivileged LXC container.
type Installer struct {
	// Runner runs apt-get, snap, systemctl, lxd and lxc.
	Runner host.Runner
	// Console reports progress.
	Console host.Console
	// OSID is the ID from /etc/os-release, such as "debian" or "ubuntu".
	OSID string
	// UIDMap is this process's UID map, normally /proc/self/uid_map.
	UIDMap string
	// GIDMap is this process's GID map, normally /proc/self/gid_map.
	GIDMap string
	// IDMapBase is the first host ID project containers map root to.
	IDMapBase int
	// IDMapSize is how many IDs project containers need.
	IDMapSize int
	// Sleep waits between snap seed checks.
	Sleep func(time.Duration)
}

const (
	// Bridge is the LXD bridge project containers attach to.
	Bridge = "lxdbr0"
	// idmapBase is the host UID/GID project container root maps to.
	idmapBase = 1000000
	// idmapSize is the ID range each project container needs.
	idmapSize = 65536
	// snapBin is where snap installs the lxc and lxd commands.
	snapBin = "/snap/bin"
)

// ErrNestedIDMapUnavailable is returned when an unprivileged LXC host does not
// delegate the ID range unprivileged project containers need.
var ErrNestedIDMapUnavailable = errors.New("unprivileged LXC host without Remote's nested UID/GID allocation")

// NewInstaller returns an Installer for this process's ID maps and Remote's
// fixed project-container idmap.
func NewInstaller(r host.Runner, console host.Console, osID string) Installer {
	return Installer{
		Runner:    r,
		Console:   console,
		OSID:      osID,
		UIDMap:    "/proc/self/uid_map",
		GIDMap:    "/proc/self/gid_map",
		IDMapBase: idmapBase,
		IDMapSize: idmapSize,
		Sleep:     time.Sleep,
	}
}

// Converge installs LXD if needed, runs `lxd init --auto` on a fresh host,
// and pins the nested idmap. It refuses to continue on an unprivileged LXC
// host that cannot keep project containers unprivileged; the console already
// explains the fix when ErrNestedIDMapUnavailable is returned.
//
// The snap path puts /snap/bin first on PATH for LXD's own commands (see
// installSnap). The caller's PATH is restored on return, so what runs after
// convergence (the host CLI installer, Go builds, an update's workspace
// upgrade) keeps the managed host CLI directory and /usr/local/bin ahead of
// /snap/bin, as the backend's unit does.
func (i Installer) Converge(ctx context.Context) error {
	path := os.Getenv("PATH")
	defer os.Setenv("PATH", path)
	nested := false
	if UnprivilegedLXCHost(ctx, i.Runner, i.UIDMap) {
		nested = true
		// Remote deliberately keeps every project container unprivileged. The
		// backend also chowns bind-mounted project data to this exact idmap,
		// so falling back to privileged inner containers would remove a
		// primary isolation boundary and break the ownership contract.
		if !NestedIDMapAvailable(i.UIDMap, i.GIDMap, i.IDMapBase, i.IDMapSize) {
			i.Console.Error("This is an unprivileged LXC host without Remote's nested UID/GID allocation.")
			i.Console.Errorf(`
  Remote project containers are intentionally unprivileged and map their root
  user to host UID/GID %d. The outer Proxmox container must expose
  the full %d-ID range beginning at %d in both
  /proc/self/uid_map and /proc/self/gid_map.

  Configure that subordinate range and enable nesting in the Proxmox container
  settings, restart the container, then run this installer again. The installer
  will not silently use privileged project containers because that weakens the
  security boundary between agent workspaces and the host.
`, i.IDMapBase, i.IDMapSize, i.IDMapBase)
			return ErrNestedIDMapUnavailable
		}
	}

	if nested && i.OSID == "debian" {
		if err := i.installNative(ctx); err != nil {
			return err
		}
	} else if err := i.installSnap(ctx); err != nil {
		return err
	}

	// `lxc network show lxdbr0` is the "initialized" probe.
	if _, err := i.Runner.Output(ctx, host.Cmd("lxc", "network", "show", Bridge)); err != nil {
		i.Console.Step("lxd init --auto")
		if err := i.Runner.Run(ctx, host.Cmd("lxd", "init", "--auto")); err != nil {
			return err
		}
	}
	if nested {
		// Debian's native package takes its initial allocation from
		// /etc/subuid; pin the profile to the idmap Remote's host-file
		// ownership code expects.
		base := strconv.Itoa(i.IDMapBase)
		if err := i.Runner.Run(ctx, host.Cmd("lxc", "profile", "set", "default", "security.idmap.base", base)); err != nil {
			return err
		}
		i.Console.OK("nested LXD uses unprivileged idmap %d-%d", i.IDMapBase, i.IDMapBase+i.IDMapSize-1)
	}
	i.Console.OK("lxd %s", i.version(ctx))
	return nil
}

// installNative installs Debian's LXD packages. Snap packages need SquashFS
// loop/FUSE mounts and the host AppArmor filesystem, which Proxmox does not
// expose to an unprivileged LXC; the native package provides the same API.
func (i Installer) installNative(ctx context.Context) error {
	if _, err := i.Runner.LookPath("lxc"); err == nil {
		return nil
	}
	i.Console.Step("Installing native Debian LXD packages for nested LXC")
	if err := i.Runner.Run(ctx, host.Cmd("apt-get", "install", "-y", "-qq", "lxd", "lxd-client")); err != nil {
		return err
	}
	return systemd.NewUnit(i.Runner, "lxd.socket").EnableNow(ctx)
}

// installSnap installs the LXD snap and puts /snap/bin first on PATH, ahead
// of the lxd-installer shims Ubuntu ships as lxc and lxd, until Converge
// returns.
//
// It checks `snap list lxd`, not for an lxc command: Ubuntu 24.04 ships the
// lxd-installer transitional package, whose /usr/bin/lxc and /usr/sbin/lxd
// shims lazily install the snap on first use, outside this retry logic.
func (i Installer) installSnap(ctx context.Context) error {
	if _, err := i.Runner.Output(ctx, host.Cmd("snap", "list", "lxd")); err != nil {
		i.Console.Step("Installing LXD via snap")
		if _, err := i.Runner.LookPath("snap"); err != nil {
			if err := i.Runner.Run(ctx, host.Cmd("apt-get", "install", "-y", "-qq", "snapd")); err != nil {
				return err
			}
			if err := systemd.NewUnit(i.Runner, "snapd.socket").EnableNow(ctx); err != nil {
				return err
			}
			for attempt := 0; attempt < 5; attempt++ {
				if i.Runner.Run(ctx, host.Cmd("snap", "wait", "system", "seed.loaded")) == nil {
					break
				}
				if i.Sleep != nil {
					i.Sleep(time.Second)
				}
			}
		}
		// Debian's packaged snapd (2.57 on 12, 2.68 on 13) is older than the
		// lxd snap requires ("assumes unsupported features: snapd2.75").
		// The snapd snap lets the packaged snapd re-exec into a current one;
		// where it is already installed (Ubuntu) this is a no-op. A failure
		// only warns: snap install lxd below reports the real error.
		if err := i.Runner.Run(ctx, host.Cmd("snap", "install", "snapd")); err != nil {
			i.Console.Warn("Could not install the snapd snap; continuing with the packaged snapd: %v", err)
		}
		if err := i.Runner.Run(ctx, host.Cmd("snap", "install", "lxd")); err != nil {
			return err
		}
	}
	return os.Setenv("PATH", snapBin+":"+os.Getenv("PATH"))
}

// version returns the LXD version for the summary line, or "ok" when lxc
// cannot report it.
func (i Installer) version(ctx context.Context) string {
	out, err := i.Runner.Output(ctx, host.Cmd("lxc", "version", "--format=csv"))
	if err != nil {
		return "ok"
	}
	line, _, _ := strings.Cut(out, "\n")
	fields := strings.Fields(strings.ReplaceAll(line, ",", " "))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}
