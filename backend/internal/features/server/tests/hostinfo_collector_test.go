package tests

import (
	"context"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/server/integration/hostinfo"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

// procFS serves a host's files from files, except that each read of
// proc/stat returns the next of stats, repeating the last, as the CPU
// counters move on between the collector's two samples.
type procFS struct {
	files fstest.MapFS
	mu    sync.Mutex
	stats []string
}

func (f *procFS) Open(name string) (fs.File, error) {
	if name != "proc/stat" || len(f.stats) == 0 {
		return f.files.Open(name)
	}
	f.mu.Lock()
	stat := f.stats[0]
	if len(f.stats) > 1 {
		f.stats = f.stats[1:]
	}
	f.mu.Unlock()
	return fstest.MapFS{name: {Data: []byte(stat)}}.Open(name)
}

// file is a host file's content.
func file(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }

// escapeMount writes path as /proc/self/mounts does.
func escapeMount(path string) string {
	return strings.NewReplacer(" ", `\040`, "\t", `\011`).Replace(path)
}

// collect runs the collector over host at now.
func collect(t *testing.T, host fs.FS, now time.Time) service.Snapshot {
	t.Helper()
	return hostinfo.New(host).Collect(context.Background(), now)
}

func TestCollectReadsTheHostFiles(t *testing.T) {
	// The mounts point at real folders, since their usage is measured.
	spaced := filepath.Join(t.TempDir(), "with space")
	if err := os.Mkdir(spaced, 0o700); err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	mounts := strings.Join([]string{
		"/dev/root / ext4 rw,relatime 0 0",
		"proc /proc proc rw 0 0",
		"tmpfs /run tmpfs rw 0 0",
		"overlay /var/lib/docker/overlay2/x/merged overlay rw 0 0",
		"/dev/root /again ext4 rw 0 0",
		"short line",
		"/dev/sdz9 /does-not-exist ext4 rw 0 0",
		"none " + escapeMount(spaced) + " virtiofs rw 0 0",
		"none " + plain + " virtiofs rw 0 0",
	}, "\n")

	// Every real interface gets its own counters; loopback is listed but
	// left out of the totals.
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	devLines := []string{
		"Inter-|   Receive                            |  Transmit",
		" face |bytes    packets errs drop fifo frame compressed multicast|bytes",
		"broken: 1 2 3",
		"unparsed: x 0 0 0 0 0 0 0 y 0 0 0 0 0 0 0",
	}
	counters := map[string][2]uint64{}
	var wantReceived, wantSent uint64
	for index, item := range interfaces {
		received, sent := uint64(1000*(index+1)), uint64(10*(index+1))
		counters[item.Name] = [2]uint64{received, sent}
		devLines = append(devLines, item.Name+": "+strconv.FormatUint(received, 10)+" 1 0 0 0 0 0 0 "+
			strconv.FormatUint(sent, 10)+" 1 0 0 0 0 0 0")
		if item.Flags&net.FlagLoopback == 0 {
			wantReceived += received
			wantSent += sent
		}
	}

	host := &procFS{
		files: fstest.MapFS{
			"proc/uptime":               file("3600.75 7000.00\n"),
			"etc/os-release":            file("NAME=\"Debian GNU/Linux\"\nPRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\n"),
			"proc/sys/kernel/osrelease": file("6.12.107+deb13-amd64\n"),
			"proc/cpuinfo":              file("processor\t: 0\nvendor_id\t: AuthenticAMD\nmodel name\t: AMD EPYC 7B13\n"),
			"proc/loadavg":              file("0.50 0.25 0.12 1/123 4567\n"),
			"proc/meminfo": file("MemTotal:       1000 kB\nMemFree:         100 kB\nMemAvailable:    400 kB\n" +
				"Buffers:          50 kB\nCached:          200 kB\nSReclaimable:     25 kB\n" +
				"SwapTotal:       200 kB\nSwapFree:        150 kB\n"),
			"proc/self/mounts": file(mounts),
			"proc/net/dev":     file(strings.Join(devLines, "\n")),
			"proc/self/fd/0":   file(""),
			"proc/self/fd/1":   file(""),
			"proc/self/fd/2":   file(""),
		},
		// total 100, idle 30+10, then total 200, idle 55+15: 70% busy.
		stats: []string{
			"cpu  50 0 10 30 10 0 0 0\ncpu0 50 0 10 30 10 0 0 0\n",
			"cpu  100 0 30 55 15 0 0 0\ncpu0 100 0 30 55 15 0 0 0\n",
		},
	}
	now := time.Unix(1_800_000_000, 0)
	snapshot := collect(t, host, now)

	hostname, _ := os.Hostname()
	wantHost := service.HostInfo{
		Hostname:     hostname,
		OS:           runtime.GOOS,
		Platform:     "Debian GNU/Linux 13 (trixie)",
		Architecture: runtime.GOARCH,
		Kernel:       "6.12.107+deb13-amd64",
		UptimeSec:    3600,
		BootedAt:     now.Unix() - 3600,
		GoVersion:    runtime.Version(),
	}
	if snapshot.Host != wantHost {
		t.Fatalf("host = %+v, want %+v", snapshot.Host, wantHost)
	}

	cpu := snapshot.CPU
	if cpu.LogicalCores != runtime.NumCPU() || cpu.Model != "AMD EPYC 7B13" {
		t.Fatalf("cpu = %+v", cpu)
	}
	if cpu.UsagePercent == nil || *cpu.UsagePercent != 70 {
		t.Fatalf("cpu usage = %v, want 70", cpu.UsagePercent)
	}
	if cpu.LoadAverage1 == nil || *cpu.LoadAverage1 != 0.5 || *cpu.LoadAverage5 != 0.25 || *cpu.LoadAverage15 != 0.12 {
		t.Fatalf("load averages = %v %v %v", cpu.LoadAverage1, cpu.LoadAverage5, cpu.LoadAverage15)
	}

	wantMemory := service.MemoryInfo{
		TotalBytes:     1000 * 1024,
		UsedBytes:      600 * 1024,
		AvailableBytes: 400 * 1024,
		FreeBytes:      100 * 1024,
		CachedBytes:    225 * 1024,
		BuffersBytes:   50 * 1024,
		UsagePercent:   60,
		SwapTotalBytes: 200 * 1024,
		SwapUsedBytes:  50 * 1024,
		SwapFreeBytes:  150 * 1024,
	}
	if snapshot.Memory != wantMemory {
		t.Fatalf("memory = %+v, want %+v", snapshot.Memory, wantMemory)
	}

	storage := snapshot.Storage
	var paths []string
	var total, used, available uint64
	for _, mount := range storage.Mounts {
		paths = append(paths, mount.Device+" "+mount.MountPath+" "+mount.Filesystem)
		total += mount.TotalBytes
		used += mount.UsedBytes
		available += mount.AvailableBytes
		if mount.TotalBytes == 0 || mount.UsagePercent < 0 || mount.UsagePercent > 100 {
			t.Fatalf("mount %+v was not measured", mount)
		}
	}
	wantPaths := []string{"/dev/root / ext4", "none " + spaced + " virtiofs", "none " + plain + " virtiofs"}
	if spaced > plain {
		wantPaths[1], wantPaths[2] = wantPaths[2], wantPaths[1]
	}
	if strings.Join(paths, "|") != strings.Join(wantPaths, "|") {
		t.Fatalf("mounts = %q, want %q", paths, wantPaths)
	}
	if storage.TotalBytes != total || storage.UsedBytes != used || storage.AvailableBytes != available {
		t.Fatalf("storage totals = %+v, want the sum of its mounts", storage)
	}

	network := snapshot.Network
	if len(network.Interfaces) != len(interfaces) {
		t.Fatalf("interfaces = %+v, want every one of %d", network.Interfaces, len(interfaces))
	}
	for index, item := range network.Interfaces {
		if index > 0 && network.Interfaces[index-1].Name >= item.Name {
			t.Fatalf("interfaces are not ordered by name: %+v", network.Interfaces)
		}
		want := counters[item.Name]
		if item.ReceivedBytes != want[0] || item.SentBytes != want[1] {
			t.Fatalf("%s counters = %d/%d, want %v", item.Name, item.ReceivedBytes, item.SentBytes, want)
		}
	}
	if network.ReceivedBytes != wantReceived || network.SentBytes != wantSent {
		t.Fatalf("network totals = %d/%d, want %d/%d without loopback",
			network.ReceivedBytes, network.SentBytes, wantReceived, wantSent)
	}

	process := snapshot.Process
	if process.PID != os.Getpid() || process.OpenFileHandles != 3 || process.Goroutines <= 0 || process.SystemMemoryBytes == 0 {
		t.Fatalf("process = %+v", process)
	}
}

func TestCollectReportsWhatItCannotReadAsMissing(t *testing.T) {
	started := time.Now()
	snapshot := collect(t, fstest.MapFS{}, time.Now())

	// Without /proc/stat there is nothing to sample, so it does not wait.
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("collecting without CPU counters took %s", elapsed)
	}
	host := snapshot.Host
	if host.UptimeSec != 0 || host.BootedAt != 0 || host.Platform != "" || host.Kernel != "" || host.OS != runtime.GOOS {
		t.Fatalf("host = %+v", host)
	}
	cpu := snapshot.CPU
	if cpu.Model != "" || cpu.UsagePercent != nil || cpu.LoadAverage1 != nil || cpu.LoadAverage5 != nil || cpu.LoadAverage15 != nil {
		t.Fatalf("cpu = %+v", cpu)
	}
	if snapshot.Memory != (service.MemoryInfo{}) {
		t.Fatalf("memory = %+v, want none", snapshot.Memory)
	}
	// Without the mount table, "/" alone is measured.
	if mounts := snapshot.Storage.Mounts; len(mounts) != 1 || mounts[0].MountPath != "/" || mounts[0].Device != "" {
		t.Fatalf("mounts = %+v, want / alone", mounts)
	}
	if snapshot.Network.ReceivedBytes != 0 || snapshot.Network.SentBytes != 0 {
		t.Fatalf("network = %+v, want no traffic", snapshot.Network)
	}
	if snapshot.Process.OpenFileHandles != 0 || snapshot.Process.PID != os.Getpid() {
		t.Fatalf("process = %+v", snapshot.Process)
	}
}

func TestCollectIgnoresMalformedHostFiles(t *testing.T) {
	snapshot := collect(t, fstest.MapFS{
		"proc/uptime":    file("soon\n"),
		"proc/stat":      file("cpu 1 2 3\n"),
		"proc/loadavg":   file("0.50 0.25\n"),
		"etc/os-release": file("NAME=Debian\n"),
		"proc/cpuinfo":   file("model name without a colon\nprocessor\t: 0\n"),
		// No MemAvailable: free, buffers, and cache are available.
		"proc/meminfo": file("MemTotal: 1000 kB\nMemFree: 100 kB\nBuffers: 50 kB\nCached: 150 kB\n" +
			"broken\nSwapTotal: lots kB\n"),
	}, time.Now())

	if snapshot.Host.UptimeSec != 0 || snapshot.Host.Platform != "" || snapshot.CPU.Model != "" {
		t.Fatalf("host = %+v, cpu = %+v", snapshot.Host, snapshot.CPU)
	}
	if snapshot.CPU.UsagePercent != nil || snapshot.CPU.LoadAverage1 != nil {
		t.Fatalf("cpu = %+v, want no usage or load", snapshot.CPU)
	}
	memory := snapshot.Memory
	if memory.AvailableBytes != 300*1024 || memory.UsedBytes != 700*1024 || memory.UsagePercent != 70 || memory.SwapTotalBytes != 0 {
		t.Fatalf("memory = %+v", memory)
	}

	for _, tc := range []struct{ name, stat, loadavg string }{
		{"no cpu line", "intr 1 2 3 4 5\n", "0.5 high 0.1\n"},
		{"unparsed counter", "cpu 1 2 x 4 5\n", "high 0.25 0.1\n"},
	} {
		snapshot := collect(t, fstest.MapFS{"proc/stat": file(tc.stat), "proc/loadavg": file(tc.loadavg)}, time.Now())
		if snapshot.CPU.UsagePercent != nil || snapshot.CPU.LoadAverage1 != nil {
			t.Errorf("%s: cpu = %+v, want no usage or load", tc.name, snapshot.CPU)
		}
	}
}

func TestCollectClampsInconsistentMemoryCounters(t *testing.T) {
	snapshot := collect(t, fstest.MapFS{
		"proc/meminfo": file("MemTotal: 100 kB\nMemAvailable: 200 kB\nSwapTotal: 10 kB\nSwapFree: 20 kB\n"),
	}, time.Now())
	want := service.MemoryInfo{TotalBytes: 100 * 1024, AvailableBytes: 100 * 1024, SwapTotalBytes: 10 * 1024, SwapFreeBytes: 10 * 1024}
	if snapshot.Memory != want {
		t.Fatalf("memory = %+v, want %+v", snapshot.Memory, want)
	}
}

func TestCollectReadsTheBoardNameOnARM(t *testing.T) {
	snapshot := collect(t, fstest.MapFS{
		"proc/cpuinfo": file("processor\t: 0\nBogoMIPS\t: 108.00\nHardware\t: BCM2835\n"),
	}, time.Now())
	if snapshot.CPU.Model != "BCM2835" {
		t.Fatalf("model = %q, want the board name", snapshot.CPU.Model)
	}
}

func TestCollectCPUUsageBetweenSamples(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second string
		want          float64
	}{
		{"counters reset", "cpu 100 0 0 40 0", "cpu 50 0 0 20 0", 0},
		{"idle counter went back", "cpu 60 0 0 40 0", "cpu 160 0 0 30 0", 100},
		{"idle grew more than the total", "cpu 60 0 0 40 0", "cpu 50 0 0 60 10", 0},
		{"no iowait column", "cpu 60 0 0 40", "cpu 120 0 0 80", 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			snapshot := collect(t, &procFS{files: fstest.MapFS{}, stats: []string{tc.first, tc.second}}, time.Now())
			if snapshot.CPU.UsagePercent == nil || *snapshot.CPU.UsagePercent != tc.want {
				t.Fatalf("usage = %v, want %v", snapshot.CPU.UsagePercent, tc.want)
			}
		})
	}
}

func TestCollectStopsSamplingWhenTheRequestEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	host := fstest.MapFS{"proc/stat": file("cpu 1 0 0 1 0\n")}

	started := time.Now()
	snapshot := hostinfo.New(host).Collect(ctx, time.Now())
	if snapshot.CPU.UsagePercent != nil {
		t.Fatalf("usage = %v, want none once the request ended", *snapshot.CPU.UsagePercent)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("collect took %s after the request ended", elapsed)
	}
}

func TestCollectReadsTheRealHost(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the collector reads Linux's /proc")
	}
	snapshot := collect(t, os.DirFS("/"), time.Now())
	hostname, _ := os.Hostname()
	if snapshot.Host.Hostname != hostname || snapshot.Host.Kernel == "" || snapshot.Host.UptimeSec <= 0 {
		t.Fatalf("host = %+v", snapshot.Host)
	}
	if snapshot.CPU.UsagePercent == nil || snapshot.CPU.LoadAverage1 == nil {
		t.Fatalf("cpu = %+v, want usage and load", snapshot.CPU)
	}
	if snapshot.Memory.TotalBytes == 0 || len(snapshot.Storage.Mounts) == 0 || len(snapshot.Network.Interfaces) == 0 {
		t.Fatalf("memory = %+v, storage = %+v, network = %+v", snapshot.Memory, snapshot.Storage, snapshot.Network)
	}
	if snapshot.Process.PID != os.Getpid() || snapshot.Process.OpenFileHandles == 0 {
		t.Fatalf("process = %+v", snapshot.Process)
	}
}
