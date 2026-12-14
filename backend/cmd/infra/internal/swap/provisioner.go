package swap

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Provisioner creates and persists the swap file.
type Provisioner struct {
	// Runner runs fallocate, dd, mkswap, swapon and sysctl.
	Runner host.Runner
	// Console reports progress.
	Console host.Console
	// Config holds the bounds and paths.
	Config Config
	// Disk reports free and total MiB on the filesystem holding path.
	Disk func(path string) (freeMiB, totalMiB int, err error)
}

// mib is one mebibyte in bytes.
const mib = 1 << 20

// NewProvisioner returns a Provisioner with the production configuration.
func NewProvisioner(r host.Runner, console host.Console) Provisioner {
	return Provisioner{Runner: r, Console: console, Config: DefaultConfig(), Disk: statfsMiB}
}

// Ensure provisions swap when the host has too little. It is idempotent and
// safe on every re-run.
func (p Provisioner) Ensure(ctx context.Context) error {
	cfg := p.Config
	ramMiB, err := p.meminfoMiB("MemTotal")
	if err != nil {
		return err
	}
	existingMiB, err := p.meminfoMiB("SwapTotal")
	if err != nil {
		return err
	}
	if existingMiB >= cfg.MinMiB {
		p.Console.OK("swap already present (%d MiB) — leaving it as is", existingMiB)
		return nil
	}

	// Probe the parent directory: the swap file may not exist yet.
	freeMiB, totalMiB, err := p.Disk(filepath.Dir(cfg.File))
	if err != nil {
		return err
	}
	target := Plan(cfg, ramMiB, existingMiB, freeMiB, totalMiB)
	if target == 0 {
		p.Console.Warn("no swap configured: %d MiB RAM, %d MiB free of %d MiB disk — not enough room to add swap safely. A large memory spike could OOM-kill dev servers.", ramMiB, freeMiB, totalMiB)
		return nil
	}

	// If our own swap file already exists and is active, we're done. If it
	// exists but isn't on (e.g. a reboot before fstab took effect), turn it on.
	if info, err := os.Stat(cfg.File); err == nil && info.Mode().IsRegular() && p.active(ctx) {
		p.Console.OK("swap file %s already active", cfg.File)
		return nil
	}

	p.Console.Step("Provisioning %d MiB swap at %s (RAM %d MiB, %d MiB free of %d MiB disk)", target, cfg.File, ramMiB, freeMiB, totalMiB)
	// A file that never became swap would only waste the disk: swapon is
	// refused inside containers, and some btrfs and zfs setups reject it.
	if err := p.create(ctx, target); err != nil {
		return errors.Join(err, removeIfPresent(cfg.File))
	}
	if err := p.persist(ctx); err != nil {
		return err
	}
	activeMiB, err := p.meminfoMiB("SwapTotal")
	if err != nil {
		return err
	}
	p.Console.OK("swap active: %d MiB (vm.swappiness=10)", activeMiB)
	return nil
}

// active reports whether the swap file is listed by swapon.
func (p Provisioner) active(ctx context.Context) bool {
	out, err := p.Runner.Output(ctx, host.Cmd("swapon", "--show=NAME", "--noheadings"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if line == p.Config.File {
			return true
		}
	}
	return false
}

// create allocates the swap file, formats it and turns it on.
func (p Provisioner) create(ctx context.Context, sizeMiB int) error {
	path := p.Config.File
	if err := p.allocate(ctx, sizeMiB); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	if _, err := p.Runner.Output(ctx, host.Cmd("mkswap", path)); err != nil {
		return err
	}
	return p.Runner.Run(ctx, host.Cmd("swapon", path))
}

// allocate creates the swap file. fallocate is instant; dd is the fallback
// when the filesystem cannot hand swapon a fallocated file.
func (p Provisioner) allocate(ctx context.Context, sizeMiB int) error {
	path := p.Config.File
	if err := removeIfPresent(path); err != nil {
		return err
	}
	if _, err := p.Runner.Output(ctx, host.Cmd("fallocate", "-l", strconv.Itoa(sizeMiB)+"M", path)); err == nil {
		return nil
	}
	if err := removeIfPresent(path); err != nil {
		return err
	}
	return p.Runner.Run(ctx, host.Cmd("dd", "if=/dev/zero", "of="+path, "bs=1M", "count="+strconv.Itoa(sizeMiB), "status=none"))
}

// persist makes the active swap file durable with an fstab entry, and keeps
// steady state in RAM with a low swappiness so swap is only a spike buffer.
func (p Provisioner) persist(ctx context.Context) error {
	cfg := p.Config
	listed, err := fstabLists(cfg.Fstab, cfg.File)
	if err != nil {
		return err
	}
	if !listed {
		fstab, err := os.OpenFile(cfg.Fstab, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, writeErr := fmt.Fprintf(fstab, "%s none swap sw 0 0\n", cfg.File)
		if err := errors.Join(writeErr, fstab.Close()); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(cfg.SwappinessConf), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(cfg.SwappinessConf, []byte("vm.swappiness=10\n"), 0o644); err != nil {
		return err
	}
	_, _ = p.Runner.Output(ctx, host.Cmd("sysctl", "-q", "vm.swappiness=10"))
	return nil
}

// meminfoMiB reads a kB field of /proc/meminfo as whole MiB.
func (p Provisioner) meminfoMiB(field string) (int, error) {
	file, err := os.Open(p.Config.Meminfo)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == field+":" {
			kB, err := strconv.Atoi(fields[1])
			if err != nil {
				return 0, fmt.Errorf("parse %s in %s: %w", field, p.Config.Meminfo, err)
			}
			return kB / 1024, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("%s missing from %s", field, p.Config.Meminfo)
}

// fstabLists reports whether an active fstab line already names file.
func fstabLists(fstab, file string) (bool, error) {
	data, err := os.ReadFile(fstab)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	quoted := regexp.QuoteMeta(file)
	pattern := regexp.MustCompile(`^[^#]*[[:space:]]` + quoted + `[[:space:]]|^` + quoted + `[[:space:]]`)
	for _, line := range strings.Split(string(data), "\n") {
		if pattern.MatchString(line) {
			return true, nil
		}
	}
	return false, nil
}

// removeIfPresent deletes path, ignoring a missing file.
func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// statfsMiB reports available and total MiB on the filesystem holding path.
func statfsMiB(path string) (int, int, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0, err
	}
	blockSize := uint64(stat.Bsize)
	return int(stat.Bavail * blockSize / mib), int(stat.Blocks * blockSize / mib), nil
}
