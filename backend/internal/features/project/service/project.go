package service

import (
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// ID is the stable key for project metadata and related records.
type ID string

// Status is the control plane's recorded project state.
type Status string

// ContainerState is the runtime's observed container state.
type ContainerState string

// Meta is the persisted project record returned by the management API.
type Meta struct {
	// CreatedRelease is the migration baseline. Older and development projects have none.
	CreatedRelease string           `json:"createdRelease,omitempty"`
	ID             ID               `json:"id"`
	Name           string           `json:"name"`
	Slug           string           `json:"slug"`
	Cwd            string           `json:"cwd"`
	ContainerName  string           `json:"containerName"`
	Status         Status           `json:"status"`
	ResourceLimits *ContainerLimits `json:"resourceLimits,omitempty"`
	Order          int64            `json:"order,omitempty"`
	ErrorMsg       string           `json:"errorMsg,omitempty"`
	SetupFailed    bool             `json:"setupFailed,omitempty"`
	SetupRepair    *SetupRepair     `json:"setupRepair,omitempty"`
	CreatedAt      int64            `json:"createdAt"`
	UpdatedAt      int64            `json:"updatedAt"`
}

// SetupRepair is durable so a restart cannot launch the same automatic repair
// again. The chat retains the complete repair transcript.
type SetupRepair struct {
	ChatID  string `json:"chatId,omitempty"`
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

// CreateInput names a new project.
type CreateInput struct {
	Name string `json:"name"`
}

// UpdateInput carries optional changes to project metadata.
type UpdateInput struct {
	Name *string `json:"name,omitempty"`
}

// ContainerInspect is a debugging snapshot of a project's container as seen
// by the container manager. Populated by Service.InspectContainer and
// exposed at GET /api/projects/{id}/container. Fields are best-effort: a
// stopped or missing container leaves dependent sub-structs zero-valued.
type ContainerInspect struct {
	Name           string                 `json:"name"`
	State          ContainerState         `json:"state"`
	BootAutostart  bool                   `json:"bootAutostart"`
	Image          string                 `json:"image,omitempty"`
	Type           string                 `json:"type,omitempty"`
	Architecture   string                 `json:"architecture,omitempty"`
	PID            int                    `json:"pid,omitempty"`
	CreatedAt      string                 `json:"createdAt,omitempty"`
	LastUsedAt     string                 `json:"lastUsedAt,omitempty"`
	Workspace      *WorkspaceInfo         `json:"workspace,omitempty"`
	Resources      *ResourceInfo          `json:"resources,omitempty"`
	Network        []NetworkInterface     `json:"network,omitempty"`
	OS             *OSInfo                `json:"os,omitempty"`
	Disks          []DiskUsage            `json:"disks,omitempty"`
	Limits         *ContainerLimits       `json:"limits,omitempty"`
	LimitOverrides *ContainerLimits       `json:"limitOverrides,omitempty"`
	Claude         ClaudeContainerStatus  `json:"claude"`
	Codex          CodexContainerStatus   `json:"codex"`
	Agents         []AgentContainerStatus `json:"agents,omitempty"`
	AuthBundles    []AuthBundleStatus     `json:"authBundles"`
}

// WorkspaceInfo identifies the host directory mounted into a container.
type WorkspaceInfo struct {
	HostSource    string `json:"hostSource"`
	ContainerPath string `json:"containerPath"`
}

// ResourceInfo summarizes process, memory, disk, and CPU usage.
type ResourceInfo struct {
	Processes          int   `json:"processes,omitempty"`
	DiskUsageBytes     int64 `json:"diskUsageBytes,omitempty"`
	MemoryCurrentBytes int64 `json:"memoryCurrentBytes,omitempty"`
	MemoryPeakBytes    int64 `json:"memoryPeakBytes,omitempty"`
	MemoryTotalBytes   int64 `json:"memoryTotalBytes,omitempty"`
	SwapCurrentBytes   int64 `json:"swapCurrentBytes,omitempty"`
	CPUUsageSeconds    int64 `json:"cpuUsageSeconds,omitempty"`
}

// NetworkInterface describes a container interface, its addresses, and traffic counters.
type NetworkInterface struct {
	Name          string   `json:"name"`
	State         string   `json:"state,omitempty"`
	Type          string   `json:"type,omitempty"`
	HostName      string   `json:"hostName,omitempty"`
	MACAddress    string   `json:"macAddress,omitempty"`
	MTU           int      `json:"mtu,omitempty"`
	Addresses     []string `json:"addresses,omitempty"`
	BytesReceived int64    `json:"bytesReceived,omitempty"`
	BytesSent     int64    `json:"bytesSent,omitempty"`
}

// OSInfo reports operating system and hardware details observed inside the container.
type OSInfo struct {
	PrettyName string `json:"prettyName,omitempty"`
	Kernel     string `json:"kernel,omitempty"`
	UptimeSec  int64  `json:"uptimeSec,omitempty"`
	CPUCount   int    `json:"cpuCount,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
}

// DiskUsage describes capacity and usage at one mount point.
type DiskUsage struct {
	MountPath  string `json:"mountPath"`
	Filesystem string `json:"filesystem,omitempty"`
	TotalBytes int64  `json:"totalBytes,omitempty"`
	UsedBytes  int64  `json:"usedBytes,omitempty"`
	AvailBytes int64  `json:"availBytes,omitempty"`
}

// ContainerLimits holds CPU, memory, and disk overrides for one container.
type ContainerLimits struct {
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
	Disk   string `json:"disk,omitempty"`
}

// ClaudeContainerStatus reports Claude installation and instruction sync state.
type ClaudeContainerStatus struct {
	Installed         bool   `json:"installed"`
	Version           string `json:"version,omitempty"`
	ClaudeMDInstalled bool   `json:"claudeMdInstalled"`
	ClaudeMDInSync    bool   `json:"claudeMdInSync"`
}

// CodexContainerStatus reports the installed Codex version.
type CodexContainerStatus struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

// AgentContainerStatus is the provider-neutral diagnostic shape returned by
// container integrations and exposed by the project inspection API. The
// Claude and Codex fields remain compatibility mirrors for older clients.
type AgentContainerStatus struct {
	ID                    string `json:"id"`
	Label                 string `json:"label"`
	Installed             bool   `json:"installed"`
	Version               string `json:"version,omitempty"`
	InstructionsPath      string `json:"instructionsPath,omitempty"`
	InstructionsInstalled bool   `json:"instructionsInstalled,omitempty"`
	InstructionsInSync    bool   `json:"instructionsInSync,omitempty"`
}

// AuthBundleStatus groups inspected credential files by bundle.
type AuthBundleStatus struct {
	Name  string                 `json:"name"`
	Files []AuthBundleFileStatus `json:"files"`
}

// AuthBundleFileStatus compares a credential file on the host and in the container.
type AuthBundleFileStatus struct {
	HostPath        string `json:"hostPath"`
	ContainerPath   string `json:"containerPath"`
	HostExists      bool   `json:"hostExists"`
	HostMTime       int64  `json:"hostMtime,omitempty"`
	ContainerExists bool   `json:"containerExists"`
	ContainerMTime  int64  `json:"containerMtime,omitempty"`
	HostNewer       bool   `json:"hostNewer"`
	ContainerNewer  bool   `json:"containerNewer"`
}

// ContainerApp describes one externally-reachable TCP listener inside the
// project's container. Surfaced by Service.ListContainerApps and used by
// the frontend's Browser drawer to populate a pick list of running apps.
type ContainerApp struct {
	Port    int    `json:"port"`
	Address string `json:"address,omitempty"`
	Process string `json:"process,omitempty"`
	PID     int    `json:"pid,omitempty"`
}

// NeedsSetupRepair recognizes both current and legacy setup failures.
func (m Meta) NeedsSetupRepair() bool {
	// Releases before this field persisted the typed error as text only.
	return m.Status == project.StatusError && (m.SetupFailed || strings.HasPrefix(m.ErrorMsg, project.ErrSetupFailed.Error()+":"))
}

// ValidID checks the length and hexadecimal alphabet of a project identifier.
func ValidID(id ID) bool {
	if len(id) < 4 || len(id) > 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// SetAgentStatuses records agent diagnostics and populates the legacy provider fields.
func (i *ContainerInspect) SetAgentStatuses(statuses []AgentContainerStatus) {
	i.Agents = append([]AgentContainerStatus(nil), statuses...)
	for _, status := range statuses {
		switch status.ID {
		case "claude":
			i.Claude = ClaudeContainerStatus{
				Installed:         status.Installed,
				Version:           status.Version,
				ClaudeMDInstalled: status.InstructionsInstalled,
				ClaudeMDInSync:    status.InstructionsInSync,
			}
		case "codex":
			i.Codex = CodexContainerStatus{
				Installed: status.Installed,
				Version:   status.Version,
			}
		}
	}
}

// Normalized trims and validates CPU, memory, and disk overrides.
func (limits ContainerLimits) Normalized() (ContainerLimits, error) {
	limits.CPU = strings.TrimSpace(limits.CPU)
	limits.Memory = strings.TrimSpace(limits.Memory)
	limits.Disk = strings.TrimSpace(limits.Disk)
	if limits.CPU != "" {
		cores, err := strconv.Atoi(limits.CPU)
		if err != nil || cores < 1 || cores > 256 {
			return ContainerLimits{}, project.ErrInvalidLimits
		}
	}
	if limits.Memory != "" && !resourceSizePattern.MatchString(limits.Memory) {
		return ContainerLimits{}, project.ErrInvalidLimits
	}
	if limits.Disk != "" && !resourceSizePattern.MatchString(limits.Disk) {
		return ContainerLimits{}, project.ErrInvalidLimits
	}
	return limits, nil
}

// limitsEmpty reports whether all resource limits inherit their defaults.
func limitsEmpty(limits ContainerLimits) bool {
	return limits.CPU == "" && limits.Memory == "" && limits.Disk == ""
}
