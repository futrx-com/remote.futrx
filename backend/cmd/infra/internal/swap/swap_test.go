package swap

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

func TestDesiredReserveAndRounding(t *testing.T) {
	cfg := DefaultConfig()
	for _, test := range []struct {
		name      string
		got, want int
	}{
		{"1 GiB RAM -> 2x", desiredMiB(cfg, 1024), 2048},
		{"2 GiB RAM -> 2x", desiredMiB(cfg, 2048), 4096},
		{"4 GiB RAM -> 1x", desiredMiB(cfg, 4096), 4096},
		{"8 GiB RAM -> 1x", desiredMiB(cfg, 8192), 8192},
		{"16 GiB RAM -> capped", desiredMiB(cfg, 16384), 8192},
		{"64 GiB RAM -> capped", desiredMiB(cfg, 65536), 8192},
		{"small disk reserves 2 GiB floor", reserveMiB(8000), 2048},
		{"large disk reserves 20%", reserveMiB(100000), 20000},
		{"rounds down to 512 multiple", roundDownMiB(3800), 3584},
		{"already a multiple", roundDownMiB(4096), 4096},
	} {
		if test.got != test.want {
			t.Errorf("%s: got %d, want %d", test.name, test.got, test.want)
		}
	}
}

func TestPlan(t *testing.T) {
	cfg := DefaultConfig()
	for _, test := range []struct {
		name                       string
		ram, existing, free, total int
		want                       int
	}{
		{"issue box: 4 GiB RAM, no swap, 40 GiB free/50 GiB disk", 4096, 0, 40960, 51200, 4096},
		{"existing swap is respected", 4096, 2048, 40960, 51200, 0},
		{"sub-minimum existing swap is ignored", 4096, 128, 40960, 51200, 4096},
		{"disk caps the swap size", 4096, 0, 5120, 9000, 3072},
		{"too little free disk -> skip", 4096, 0, 2200, 8000, 0},
		{"fitted below minimum -> skip", 4096, 0, 2300, 6000, 0},
		{"1 GiB box gets 2x on a roomy disk", 1024, 0, 40960, 51200, 2048},
		{"32 GiB box capped at max", 32768, 0, 100000, 200000, 8192},
	} {
		if got := Plan(cfg, test.ram, test.existing, test.free, test.total); got != test.want {
			t.Errorf("%s: got %d, want %d", test.name, got, test.want)
		}
	}
}

// testProvisioner returns a Provisioner on temporary files with the given
// meminfo values, and the runner it uses.
func testProvisioner(t *testing.T, ramMiB, swapMiB int) (Provisioner, *hosttest.Runner, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.File = filepath.Join(dir, "swapfile")
	cfg.Fstab = filepath.Join(dir, "fstab")
	cfg.SwappinessConf = filepath.Join(dir, "sysctl.d", "swappiness.conf")
	cfg.Meminfo = filepath.Join(dir, "meminfo")
	writeMeminfo(t, cfg.Meminfo, ramMiB, swapMiB)
	if err := os.WriteFile(cfg.Fstab, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	runner := hosttest.New(t)
	var out bytes.Buffer
	return Provisioner{
		Runner:  runner,
		Console: host.Console{Out: &out, Err: &out},
		Config:  cfg,
		Disk:    func(string) (int, int, error) { return 40960, 51200, nil },
	}, runner, &out
}

// writeMeminfo writes a minimal /proc/meminfo.
func writeMeminfo(t *testing.T, path string, ramMiB, swapMiB int) {
	t.Helper()
	content := fmt.Sprintf("MemTotal:       %d kB\nMemFree:        1000 kB\nSwapTotal:      %d kB\n", ramMiB*1024, swapMiB*1024)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureProvisionsAndPersists(t *testing.T) {
	provisioner, runner, _ := testProvisioner(t, 4096, 0)
	cfg := provisioner.Config
	runner.On("fallocate").Do(func(c host.Command) (string, error) {
		if got := c.String(); got != "fallocate -l 4096M "+cfg.File {
			t.Errorf("fallocate = %q", got)
		}
		return "", os.WriteFile(cfg.File, nil, 0o644)
	})
	runner.On("mkswap " + cfg.File)
	runner.On("swapon " + cfg.File).Do(func(host.Command) (string, error) {
		writeMeminfo(t, cfg.Meminfo, 4096, 4096)
		return "", nil
	})
	runner.On("sysctl -q vm.swappiness=10").Fail(255, "read-only /proc")

	if err := provisioner.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cfg.File)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("swap file mode = %v, %v", info, err)
	}
	fstab, _ := os.ReadFile(cfg.Fstab)
	if string(fstab) != cfg.File+" none swap sw 0 0\n" {
		t.Fatalf("fstab = %q", fstab)
	}
	swappiness, _ := os.ReadFile(cfg.SwappinessConf)
	if string(swappiness) != "vm.swappiness=10\n" {
		t.Fatalf("swappiness drop-in = %q", swappiness)
	}
	if runner.Ran("dd") {
		t.Fatal("dd ran although fallocate succeeded")
	}

	// A second persist does not stack another fstab entry.
	if err := provisioner.persist(context.Background()); err != nil {
		t.Fatal(err)
	}
	fstab, _ = os.ReadFile(cfg.Fstab)
	if strings.Count(string(fstab), cfg.File) != 1 {
		t.Fatalf("fstab entry duplicated: %q", fstab)
	}
}

func TestEnsureFallsBackToDD(t *testing.T) {
	provisioner, runner, _ := testProvisioner(t, 1024, 0)
	cfg := provisioner.Config
	runner.On("fallocate").Do(func(host.Command) (string, error) {
		_ = os.WriteFile(cfg.File, []byte("holes"), 0o644)
		return "", &host.ExitError{Command: "fallocate", Code: 1}
	})
	runner.On("dd if=/dev/zero of=" + cfg.File + " bs=1M count=2048 status=none").Do(func(host.Command) (string, error) {
		return "", os.WriteFile(cfg.File, nil, 0o644)
	})
	runner.On("mkswap")
	runner.On("swapon")
	runner.On("sysctl")
	if err := provisioner.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !runner.Ran("dd ") {
		t.Fatal("dd fallback did not run")
	}
}

func TestEnsureRemovesASwapFileThatCannotBeTurnedOn(t *testing.T) {
	provisioner, runner, _ := testProvisioner(t, 1024, 0)
	cfg := provisioner.Config
	runner.On("fallocate").Do(func(host.Command) (string, error) {
		return "", os.WriteFile(cfg.File, nil, 0o644)
	})
	runner.On("mkswap")
	runner.On("swapon "+cfg.File).Fail(255, "swapon failed: Operation not permitted")
	if err := provisioner.Ensure(context.Background()); err == nil {
		t.Fatal("a refused swapon was reported as success")
	}
	if _, err := os.Stat(cfg.File); !os.IsNotExist(err) {
		t.Fatalf("the unusable swap file was left on disk: %v", err)
	}
	if fstab, _ := os.ReadFile(cfg.Fstab); len(fstab) != 0 {
		t.Fatalf("fstab names a swap file that never worked: %q", fstab)
	}
}

func TestEnsureLeavesExistingSwap(t *testing.T) {
	provisioner, runner, out := testProvisioner(t, 4096, 4096)
	if err := provisioner.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.Calls()) != 0 {
		t.Fatalf("ran commands with swap present: %q", runner.Calls())
	}
	if !strings.Contains(out.String(), "swap already present (4096 MiB) — leaving it as is") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestEnsureWarnsWithoutRoom(t *testing.T) {
	provisioner, runner, out := testProvisioner(t, 4096, 0)
	provisioner.Disk = func(string) (int, int, error) { return 2200, 8000, nil }
	if err := provisioner.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.Calls()) != 0 {
		t.Fatalf("ran commands without room: %q", runner.Calls())
	}
	if !strings.Contains(out.String(), "no swap configured: 4096 MiB RAM, 2200 MiB free of 8000 MiB disk") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestEnsureSkipsActiveSwapFile(t *testing.T) {
	provisioner, runner, out := testProvisioner(t, 4096, 0)
	cfg := provisioner.Config
	if err := os.WriteFile(cfg.File, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runner.On("swapon --show=NAME --noheadings").Return(cfg.File + "\n")
	if err := provisioner.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "swap file "+cfg.File+" already active") {
		t.Fatalf("output = %q", out.String())
	}
	if runner.Ran("fallocate") {
		t.Fatal("reallocated an active swap file")
	}
}

func TestFstabListsIgnoresComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fstab")
	for content, want := range map[string]bool{
		"/swapfile none swap sw 0 0\n":                 true,
		"UUID=x / ext4 defaults 0 1\n":                 false,
		"# /swapfile none swap sw 0 0\n":               false,
		"#old\n  /swapfile\tnone swap sw 0 0\n":        true,
		"/swapfile.old none swap sw 0 0\n":             false,
		"LABEL=x / ext4 defaults 0 1\n/swapfile\tnone": true,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := fstabLists(path, "/swapfile"); err != nil || got != want {
			t.Errorf("fstabLists(%q) = %v, %v; want %v", content, got, err, want)
		}
	}
	if got, err := fstabLists(filepath.Join(t.TempDir(), "missing"), "/swapfile"); err != nil || got {
		t.Fatalf("missing fstab = %v, %v", got, err)
	}
}
