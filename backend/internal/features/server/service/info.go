package service

// Info is what the server info page shows: the host this server runs on,
// its CPU, memory, storage, and network, and this process, collected at
// CollectedAt (Unix seconds).
type Info struct {
	CollectedAt int64       `json:"collectedAt"`
	Host        HostInfo    `json:"host"`
	CPU         CPUInfo     `json:"cpu"`
	Memory      MemoryInfo  `json:"memory"`
	Storage     StorageInfo `json:"storage"`
	Network     NetworkInfo `json:"network"`
	Process     ProcessInfo `json:"process"`
}

// Snapshot is what the HostCollector reads from the host. Service.Info
// stamps it with what only the running process knows: its version, folders,
// and uptime.
type Snapshot struct {
	Host    HostInfo
	CPU     CPUInfo
	Memory  MemoryInfo
	Storage StorageInfo
	Network NetworkInfo
	Process ProcessInfo
}

// HostInfo names the host, its operating system, and this build. UptimeSec
// and BootedAt are the host's; ServiceUptimeSec is this process's.
type HostInfo struct {
	Hostname         string `json:"hostname"`
	OS               string `json:"os"`
	Platform         string `json:"platform,omitempty"`
	Architecture     string `json:"architecture"`
	Kernel           string `json:"kernel,omitempty"`
	UptimeSec        int64  `json:"uptimeSec,omitempty"`
	BootedAt         int64  `json:"bootedAt,omitempty"`
	ServiceUptimeSec int64  `json:"serviceUptimeSec"`
	AppVersion       string `json:"appVersion"`
	GoVersion        string `json:"goVersion"`
	DataPath         string `json:"dataPath"`
	WorkspacePath    string `json:"workspacePath"`
}

// CPUInfo is the host's processors, their usage over a short sample, and
// the load averages. A value the host does not report is nil.
type CPUInfo struct {
	LogicalCores  int      `json:"logicalCores"`
	Model         string   `json:"model,omitempty"`
	UsagePercent  *float64 `json:"usagePercent,omitempty"`
	LoadAverage1  *float64 `json:"loadAverage1,omitempty"`
	LoadAverage5  *float64 `json:"loadAverage5,omitempty"`
	LoadAverage15 *float64 `json:"loadAverage15,omitempty"`
}

// MemoryInfo is the host's memory and swap, in bytes.
type MemoryInfo struct {
	TotalBytes     uint64  `json:"totalBytes"`
	UsedBytes      uint64  `json:"usedBytes"`
	AvailableBytes uint64  `json:"availableBytes"`
	FreeBytes      uint64  `json:"freeBytes"`
	CachedBytes    uint64  `json:"cachedBytes"`
	BuffersBytes   uint64  `json:"buffersBytes"`
	UsagePercent   float64 `json:"usagePercent"`
	SwapTotalBytes uint64  `json:"swapTotalBytes"`
	SwapUsedBytes  uint64  `json:"swapUsedBytes"`
	SwapFreeBytes  uint64  `json:"swapFreeBytes"`
}

// StorageInfo totals the host's mounted file systems, in bytes.
type StorageInfo struct {
	TotalBytes     uint64         `json:"totalBytes"`
	UsedBytes      uint64         `json:"usedBytes"`
	AvailableBytes uint64         `json:"availableBytes"`
	UsagePercent   float64        `json:"usagePercent"`
	Mounts         []StorageMount `json:"mounts"`
}

// StorageMount is one mounted file system, in bytes.
type StorageMount struct {
	Device         string  `json:"device,omitempty"`
	MountPath      string  `json:"mountPath"`
	Filesystem     string  `json:"filesystem,omitempty"`
	TotalBytes     uint64  `json:"totalBytes"`
	UsedBytes      uint64  `json:"usedBytes"`
	AvailableBytes uint64  `json:"availableBytes"`
	UsagePercent   float64 `json:"usagePercent"`
}

// NetworkInfo is the host's network interfaces. ReceivedBytes and SentBytes
// total every interface except loopback.
type NetworkInfo struct {
	ReceivedBytes uint64             `json:"receivedBytes"`
	SentBytes     uint64             `json:"sentBytes"`
	Interfaces    []NetworkInterface `json:"interfaces"`
}

// NetworkInterface is one network interface, its addresses, and its traffic
// counters in bytes.
type NetworkInterface struct {
	Name          string   `json:"name"`
	MTU           int      `json:"mtu,omitempty"`
	HardwareAddr  string   `json:"hardwareAddress,omitempty"`
	Addresses     []string `json:"addresses,omitempty"`
	ReceivedBytes uint64   `json:"receivedBytes"`
	SentBytes     uint64   `json:"sentBytes"`
	Loopback      bool     `json:"loopback"`
	Up            bool     `json:"up"`
}

// ProcessInfo is this server process: its ID, goroutines, open files, and
// Go memory in bytes.
type ProcessInfo struct {
	PID               int    `json:"pid"`
	Goroutines        int    `json:"goroutines"`
	OpenFileHandles   int    `json:"openFileHandles,omitempty"`
	AllocatedBytes    uint64 `json:"allocatedBytes"`
	HeapInUseBytes    uint64 `json:"heapInUseBytes"`
	SystemMemoryBytes uint64 `json:"systemMemoryBytes"`
}
