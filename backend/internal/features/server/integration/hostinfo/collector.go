// Package hostinfo reads the host's resources for the server info page: its
// operating system, CPU, memory, mounted file systems, network interfaces,
// and this process. It reads Linux's /proc and /etc/os-release, and reports
// what it cannot read as zero or absent rather than failing.
package hostinfo

import (
	"bufio"
	"context"
	"io/fs"
	"math"
	"net"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

var _ service.HostCollector = (*Collector)(nil)

// Collector reads the host's files from root. Everything else it reports,
// such as the hostname, the network interfaces, file system usage, and the
// Go runtime, comes from the running system itself.
type Collector struct {
	root fs.FS
}

// cpuSample is one reading of the aggregate CPU counters in /proc/stat, in
// clock ticks.
type cpuSample struct {
	total uint64
	idle  uint64
}

// mountTarget is one mounted file system from /proc/self/mounts.
type mountTarget struct {
	device     string
	mountPath  string
	filesystem string
}

// New returns a Collector that reads the host's files from root, which is
// os.DirFS("/") in production.
func New(root fs.FS) *Collector {
	return &Collector{root: root}
}

// Collect reads a snapshot of the host at now. CPU usage is sampled over
// 120ms; when ctx ends first, the snapshot is returned without it.
func (c *Collector) Collect(ctx context.Context, now time.Time) service.Snapshot {
	uptime := c.readUptime()
	hostname, _ := os.Hostname()
	memory := c.readMemoryInfo()
	load1, load5, load15 := c.readLoadAverage()
	cpuStart, cpuAvailable := c.readCPUSample()

	snapshot := service.Snapshot{
		Host: service.HostInfo{
			Hostname:     hostname,
			OS:           runtime.GOOS,
			Platform:     c.readOSPrettyName(),
			Architecture: runtime.GOARCH,
			Kernel:       c.readTrimmedFile("proc/sys/kernel/osrelease"),
			UptimeSec:    uptime,
			GoVersion:    runtime.Version(),
		},
		CPU: service.CPUInfo{
			LogicalCores:  runtime.NumCPU(),
			Model:         c.readCPUModel(),
			LoadAverage1:  load1,
			LoadAverage5:  load5,
			LoadAverage15: load15,
		},
		Memory:  memory,
		Storage: c.readStorageInfo(),
		Network: c.readNetworkInfo(),
		Process: c.readProcessInfo(),
	}
	if uptime > 0 {
		snapshot.Host.BootedAt = now.Add(-time.Duration(uptime) * time.Second).Unix()
	}

	if cpuAvailable {
		timer := time.NewTimer(120 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return snapshot
		case <-timer.C:
			if cpuEnd, ok := c.readCPUSample(); ok {
				usage := cpuUsage(cpuStart, cpuEnd)
				snapshot.CPU.UsagePercent = &usage
			}
		}
	}

	return snapshot
}

// readCPUSample reads the aggregate "cpu" line of /proc/stat, reporting false
// when it is missing or malformed.
func (c *Collector) readCPUSample() (cpuSample, bool) {
	line := firstLine(c.readTrimmedFile("proc/stat"))
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuSample{}, false
	}
	var values []uint64
	for _, raw := range fields[1:] {
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return cpuSample{}, false
		}
		values = append(values, value)
	}
	var total uint64
	for _, value := range values {
		total += value
	}
	idle := values[3]
	if len(values) > 4 {
		idle += values[4]
	}
	return cpuSample{total: total, idle: idle}, true
}

// readLoadAverage reads the 1, 5, and 15 minute load averages from
// /proc/loadavg, or nil for all three when they cannot be read.
func (c *Collector) readLoadAverage() (*float64, *float64, *float64) {
	fields := strings.Fields(c.readTrimmedFile("proc/loadavg"))
	if len(fields) < 3 {
		return nil, nil, nil
	}
	values := make([]*float64, 3)
	for index := range values {
		value, err := strconv.ParseFloat(fields[index], 64)
		if err != nil {
			return nil, nil, nil
		}
		values[index] = &value
	}
	return values[0], values[1], values[2]
}

// readMemoryInfo reads memory and swap from /proc/meminfo. Without
// MemAvailable, available memory is free plus buffers plus cache.
func (c *Collector) readMemoryInfo() service.MemoryInfo {
	values := parseMemInfo(c.readTrimmedFile("proc/meminfo"))
	total := values["MemTotal"]
	available := values["MemAvailable"]
	if available == 0 {
		available = values["MemFree"] + values["Buffers"] + values["Cached"]
	}
	if available > total {
		available = total
	}
	used := total - available
	swapTotal := values["SwapTotal"]
	swapFree := values["SwapFree"]
	if swapFree > swapTotal {
		swapFree = swapTotal
	}
	return service.MemoryInfo{
		TotalBytes:     total,
		UsedBytes:      used,
		AvailableBytes: available,
		FreeBytes:      values["MemFree"],
		CachedBytes:    values["Cached"] + values["SReclaimable"],
		BuffersBytes:   values["Buffers"],
		UsagePercent:   percent(used, total),
		SwapTotalBytes: swapTotal,
		SwapUsedBytes:  swapTotal - swapFree,
		SwapFreeBytes:  swapFree,
	}
}

// readStorageInfo reports the usage of every real mounted file system, or of
// "/" when the mounts cannot be read. A mount that cannot be measured is
// left out.
func (c *Collector) readStorageInfo() service.StorageInfo {
	targets := c.readMountTargets()
	if len(targets) == 0 {
		targets = []mountTarget{{mountPath: "/"}}
	}

	storage := service.StorageInfo{Mounts: make([]service.StorageMount, 0, len(targets))}
	for _, target := range targets {
		var stat syscall.Statfs_t
		if err := syscall.Statfs(target.mountPath, &stat); err != nil {
			continue
		}
		blockSize := uint64(stat.Bsize)
		total := stat.Blocks * blockSize
		available := stat.Bavail * blockSize
		free := stat.Bfree * blockSize
		used := uint64(0)
		if total > free {
			used = total - free
		}
		storage.Mounts = append(storage.Mounts, service.StorageMount{
			Device:         target.device,
			MountPath:      target.mountPath,
			Filesystem:     target.filesystem,
			TotalBytes:     total,
			UsedBytes:      used,
			AvailableBytes: available,
			UsagePercent:   percent(used, total),
		})
		storage.TotalBytes += total
		storage.UsedBytes += used
		storage.AvailableBytes += available
	}
	storage.UsagePercent = percent(storage.UsedBytes, storage.TotalBytes)
	return storage
}

// readMountTargets lists the mounts in /proc/self/mounts once per device,
// leaving out pseudo file systems and overlays other than "/", with "/"
// first and the rest by path.
func (c *Collector) readMountTargets() []mountTarget {
	file, err := c.root.Open("proc/self/mounts")
	if err != nil {
		return nil
	}
	defer file.Close()

	seenDevices := make(map[string]bool)
	var targets []mountTarget
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 || pseudoFilesystem(fields[2]) {
			continue
		}
		device := unescapeMountField(fields[0])
		mountPath := unescapeMountField(fields[1])
		if device == "overlay" && mountPath != "/" {
			continue
		}
		key := device
		if key == "none" || key == "" {
			key = device + "\x00" + mountPath
		}
		if seenDevices[key] {
			continue
		}
		seenDevices[key] = true
		targets = append(targets, mountTarget{device: device, mountPath: mountPath, filesystem: fields[2]})
	}
	sort.Slice(targets, func(i, j int) bool {
		iRoot := targets[i].mountPath == "/"
		jRoot := targets[j].mountPath == "/"
		if iRoot != jRoot {
			return iRoot
		}
		return targets[i].mountPath < targets[j].mountPath
	})
	return targets
}

// readNetworkInfo lists the host's network interfaces by name with their
// counters from /proc/net/dev, totalling every interface but loopback.
func (c *Collector) readNetworkInfo() service.NetworkInfo {
	counters := readNetworkCounters(c.readTrimmedFile("proc/net/dev"))
	interfaces, _ := net.Interfaces()
	result := service.NetworkInfo{Interfaces: make([]service.NetworkInterface, 0, len(interfaces))}
	for _, item := range interfaces {
		addresses, _ := item.Addrs()
		addressStrings := make([]string, 0, len(addresses))
		for _, address := range addresses {
			addressStrings = append(addressStrings, address.String())
		}
		counter := counters[item.Name]
		loopback := item.Flags&net.FlagLoopback != 0
		result.Interfaces = append(result.Interfaces, service.NetworkInterface{
			Name:          item.Name,
			MTU:           item.MTU,
			HardwareAddr:  item.HardwareAddr.String(),
			Addresses:     addressStrings,
			ReceivedBytes: counter[0],
			SentBytes:     counter[1],
			Loopback:      loopback,
			Up:            item.Flags&net.FlagUp != 0,
		})
		if !loopback {
			result.ReceivedBytes += counter[0]
			result.SentBytes += counter[1]
		}
	}
	sort.Slice(result.Interfaces, func(i, j int) bool {
		return result.Interfaces[i].Name < result.Interfaces[j].Name
	})
	return result
}

// readProcessInfo reports this process: its ID, goroutines, Go memory, and
// the open file handles listed in /proc/self/fd.
func (c *Collector) readProcessInfo() service.ProcessInfo {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	openHandles := 0
	if entries, err := fs.ReadDir(c.root, "proc/self/fd"); err == nil {
		openHandles = len(entries)
	}
	return service.ProcessInfo{
		PID:               os.Getpid(),
		Goroutines:        runtime.NumGoroutine(),
		OpenFileHandles:   openHandles,
		AllocatedBytes:    memory.Alloc,
		HeapInUseBytes:    memory.HeapInuse,
		SystemMemoryBytes: memory.Sys,
	}
}

// readUptime reads the host's uptime in whole seconds from /proc/uptime, or
// 0 when it cannot be read.
func (c *Collector) readUptime() int64 {
	fields := strings.Fields(c.readTrimmedFile("proc/uptime"))
	if len(fields) == 0 {
		return 0
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return int64(value)
}

// readOSPrettyName reads PRETTY_NAME from /etc/os-release, or "" when it is
// missing.
func (c *Collector) readOSPrettyName() string {
	file, err := c.root.Open("etc/os-release")
	if err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "PRETTY_NAME=") {
			continue
		}
		return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
	}
	return ""
}

// readCPUModel reads the first "model name" or "Hardware" entry of
// /proc/cpuinfo, or "" when there is none.
func (c *Collector) readCPUModel() string {
	file, err := c.root.Open("proc/cpuinfo")
	if err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "model name") && !strings.HasPrefix(line, "Hardware") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			return strings.TrimSpace(parts[1])
		}
	}
	return ""
}

// readTrimmedFile returns the file at path under root without surrounding
// space, or "" when it cannot be read.
func (c *Collector) readTrimmedFile(path string) string {
	content, err := fs.ReadFile(c.root, path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

// cpuUsage is the share of the time between two samples the CPUs were busy,
// as a percentage.
func cpuUsage(start, end cpuSample) float64 {
	if end.total <= start.total {
		return 0
	}
	totalDelta := end.total - start.total
	idleDelta := uint64(0)
	if end.idle > start.idle {
		idleDelta = end.idle - start.idle
	}
	if idleDelta > totalDelta {
		idleDelta = totalDelta
	}
	return roundedPercent(float64(totalDelta-idleDelta) * 100 / float64(totalDelta))
}

// parseMemInfo reads /proc/meminfo's "Name: value kB" lines into bytes by
// name, skipping lines it cannot parse.
func parseMemInfo(content string) map[string]uint64 {
	values := make(map[string]uint64)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		values[strings.TrimSuffix(fields[0], ":")] = value * 1024
	}
	return values
}

// pseudoFilesystem reports whether filesystem holds no user data, such as
// proc or tmpfs.
func pseudoFilesystem(filesystem string) bool {
	switch filesystem {
	case "autofs", "bpf", "cgroup", "cgroup2", "configfs", "debugfs", "devpts",
		"devtmpfs", "efivarfs", "fusectl", "hugetlbfs", "mqueue", "proc", "pstore",
		"ramfs", "securityfs", "squashfs", "sysfs", "tmpfs", "tracefs":
		return true
	default:
		return false
	}
}

// unescapeMountField decodes the octal escapes /proc/self/mounts uses for
// space, tab, newline, and backslash.
func unescapeMountField(value string) string {
	replacer := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	return replacer.Replace(value)
}

// readNetworkCounters parses /proc/net/dev into received and sent bytes by
// interface name, skipping lines it cannot parse.
func readNetworkCounters(content string) map[string][2]uint64 {
	counters := make(map[string][2]uint64)
	for _, line := range strings.Split(content, "\n") {
		nameAndValues := strings.SplitN(line, ":", 2)
		if len(nameAndValues) != 2 {
			continue
		}
		fields := strings.Fields(nameAndValues[1])
		if len(fields) < 9 {
			continue
		}
		received, receiveErr := strconv.ParseUint(fields[0], 10, 64)
		sent, sendErr := strconv.ParseUint(fields[8], 10, 64)
		if receiveErr == nil && sendErr == nil {
			counters[strings.TrimSpace(nameAndValues[0])] = [2]uint64{received, sent}
		}
	}
	return counters
}

// firstLine returns value up to its first newline.
func firstLine(value string) string {
	if index := strings.IndexByte(value, '\n'); index >= 0 {
		return value[:index]
	}
	return value
}

// percent is used as a percentage of total, rounded to one decimal, or 0
// when total is 0.
func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return roundedPercent(float64(used) * 100 / float64(total))
}

// roundedPercent rounds value to one decimal, mapping NaN and infinities to
// 0.
func roundedPercent(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return math.Round(value*10) / 10
}
