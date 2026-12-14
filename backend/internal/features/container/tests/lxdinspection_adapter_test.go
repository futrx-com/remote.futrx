package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	lxdinspection "github.com/futrx-com/remote.futrx.com/internal/features/container/integration/inspection"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/profiles"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

type lxdinspectionResponse struct {
	output string
	err    error
}

type lxdinspectionRecordingRunner struct {
	responses map[string]lxdinspectionResponse
	fallback  lxdinspectionResponse
	respond   func(args []string) lxdinspectionResponse
	calls     []string
}

func (*lxdinspectionRecordingRunner) Available() bool { return true }

func (r *lxdinspectionRecordingRunner) Run(_ context.Context, args ...string) (string, error) {
	joined := strings.Join(args, " ")
	r.calls = append(r.calls, joined)
	if r.respond != nil {
		response := r.respond(args)
		return response.output, response.err
	}
	if response, ok := r.responses[joined]; ok {
		return response.output, response.err
	}
	return r.fallback.output, r.fallback.err
}

func (*lxdinspectionRecordingRunner) RunStdin(context.Context, io.Reader, ...string) (string, error) {
	return "", nil
}

func TestLXDInspectionLXDProbesPopulateProviderNeutralSnapshot(t *testing.T) {
	runner := &lxdinspectionRecordingRunner{responses: map[string]lxdinspectionResponse{
		"query /1.0/instances/c1": {output: `{
			"architecture":"x86_64",
			"type":"container",
			"created_at":"2026-01-02T03:04:05Z",
			"last_used_at":"2026-01-03T04:05:06Z",
			"config":{
				"boot.autostart":"true",
				"image.alias":"futrx-base",
				"limits.cpu":"4"
			},
			"expanded_config":{
				"limits.cpu":"2",
				"limits.memory":"8GiB"
			},
			"expanded_devices":{"root":{"type":"disk","path":"/","size":"40GiB"}},
			"devices":{"workspace":{"source":"/host/workspace","path":"/workspace"}}
		}`},
		"query /1.0/instances/c1/state": {output: `{
			"pid":42,
			"processes":7,
			"cpu":{"usage":3000000000},
			"disk":{"root":{"usage":100,"total":200}},
			"memory":{"usage":10,"usage_peak":20,"total":30,"swap_usage":4},
			"network":{"eth0":{
				"hwaddr":"00:11:22:33:44:55",
				"host_name":"veth0",
				"mtu":1500,
				"state":"up",
				"type":"broadcast",
				"counters":{"bytes_received":12,"bytes_sent":13},
				"addresses":[{"address":"10.0.0.2","netmask":"24"}]
			}}
		}`},
	}}
	adapter := lxdinspection.NewAdapter(runner, profiles.NewCatalog(nil))
	out := projectservice.ContainerInspect{Name: "c1"}

	adapter.InspectConfiguration(context.Background(), "c1", &out)
	adapter.InspectRuntime(context.Background(), "c1", &out)

	if out.Architecture != "x86_64" || out.Type != "container" || !out.BootAutostart || out.Image != "futrx-base" {
		t.Fatalf("configuration fields = %#v", out)
	}
	if out.Limits == nil || *out.Limits != (project.ContainerLimits{CPU: "4", Memory: "8GiB", Disk: "40GiB"}) {
		t.Fatalf("limits = %#v", out.Limits)
	}
	if out.Workspace == nil || out.Workspace.HostSource != "/host/workspace" || out.Workspace.ContainerPath != "/workspace" {
		t.Fatalf("workspace = %#v", out.Workspace)
	}
	if out.PID != 42 || out.Resources == nil || out.Resources.Processes != 7 || out.Resources.CPUUsageSeconds != 3 || out.Resources.DiskUsageBytes != 100 {
		t.Fatalf("runtime fields = %#v", out)
	}
	if len(out.Network) != 1 || out.Network[0].Name != "eth0" || !reflect.DeepEqual(out.Network[0].Addresses, []string{"10.0.0.2/24"}) {
		t.Fatalf("network = %#v", out.Network)
	}
}

func TestLXDInspectionLXDProbeFailuresLeaveExistingSnapshotUntouched(t *testing.T) {
	runner := &lxdinspectionRecordingRunner{fallback: lxdinspectionResponse{err: errors.New("query failed")}}
	adapter := lxdinspection.NewAdapter(runner, profiles.NewCatalog(nil))
	want := projectservice.ContainerInspect{Name: "c1", State: project.ContainerStateRunning}
	got := want

	adapter.InspectConfiguration(context.Background(), "c1", &got)
	adapter.InspectRuntime(context.Background(), "c1", &got)

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot = %#v, want %#v", got, want)
	}
}

func TestLXDInspectionGuestAndAgentProbesTranslateCommandOutput(t *testing.T) {
	runner := &lxdinspectionRecordingRunner{respond: func(args []string) lxdinspectionResponse {
		joined := strings.Join(args, " ")
		switch joined {
		case "exec c1 -- which claude":
			return lxdinspectionResponse{}
		case "exec c1 -- claude version --short":
			return lxdinspectionResponse{output: "claude 1.2.3\n"}
		}
		if len(args) >= 5 && args[0] == "exec" && args[3] == "sh" && args[4] == "-c" {
			return lxdinspectionResponse{output: `=== OS_RELEASE ===
PRETTY_NAME="Ubuntu 24.04"
=== KERNEL ===
6.8.0
=== HOSTNAME ===
c1
=== NPROC ===
4
=== UPTIME ===
12.75 1.00
=== DF ===
Filesystem 1B-blocks Used Available Capacity MountedOn
/dev/root 1000 400 600 40% /
=== END ===
`}
		}
		return lxdinspectionResponse{err: errors.New("unexpected command: " + joined)}
	}}
	catalog := profiles.NewCatalog([]harnessprovisioning.Profile{{
		ID:  "claude",
		CLI: harnessprovisioning.CLISpec{Name: "Claude Code", Binary: "claude", VersionArgs: []string{"version", "--short"}},
	}})
	adapter := lxdinspection.NewAdapter(runner, catalog)

	osInfo, disks := adapter.InspectGuest(context.Background(), "c1")
	agents := adapter.InspectAgents(context.Background(), "c1")

	if osInfo == nil || *osInfo != (projectservice.OSInfo{
		PrettyName: "Ubuntu 24.04",
		Kernel:     "6.8.0",
		Hostname:   "c1",
		CPUCount:   4,
		UptimeSec:  12,
	}) {
		t.Fatalf("OS = %#v", osInfo)
	}
	if want := []projectservice.DiskUsage{{
		MountPath:  "/",
		Filesystem: "/dev/root",
		TotalBytes: 1000,
		UsedBytes:  400,
		AvailBytes: 600,
	}}; !reflect.DeepEqual(disks, want) {
		t.Fatalf("disks = %#v, want %#v", disks, want)
	}
	if want := []projectservice.AgentContainerStatus{{
		ID:        "claude",
		Label:     "Claude Code",
		Installed: true,
		Version:   "claude 1.2.3",
	}}; !reflect.DeepEqual(agents, want) {
		t.Fatalf("agents = %#v, want %#v", agents, want)
	}
}

func TestLXDInspectionCredentialProbeGatesGuestStatsByState(t *testing.T) {
	hostPath := filepath.Join(t.TempDir(), "credentials.json")
	if err := os.WriteFile(hostPath, []byte("{}"), 0o600); err != nil {
		t.Fatalf("write host credential: %v", err)
	}
	hostTime := time.Unix(200, 0)
	if err := os.Chtimes(hostPath, hostTime, hostTime); err != nil {
		t.Fatalf("set host credential time: %v", err)
	}
	runner := &lxdinspectionRecordingRunner{responses: map[string]lxdinspectionResponse{
		"exec c1 -- stat -c %Y /root/.credentials.json": {output: "100\n"},
	}}
	catalog := profiles.NewCatalog([]harnessprovisioning.Profile{{
		Credentials: harnessprovisioning.CredentialSpec{
			Name: "claude",
			Files: []harnessprovisioning.CredentialFile{{
				HostPath:      hostPath,
				ContainerPath: "/root/.credentials.json",
			}},
		},
	}})
	adapter := lxdinspection.NewAdapter(runner, catalog)

	stopped := adapter.InspectCredentials(context.Background(), "c1", project.ContainerStateStopped)
	if len(runner.calls) != 0 {
		t.Fatalf("stopped probe executed guest commands: %v", runner.calls)
	}
	if len(stopped) != 1 || len(stopped[0].Files) != 1 || !stopped[0].Files[0].HostExists || stopped[0].Files[0].ContainerExists {
		t.Fatalf("stopped credentials = %#v", stopped)
	}

	running := adapter.InspectCredentials(context.Background(), "c1", project.ContainerStateRunning)
	file := running[0].Files[0]
	if !file.HostExists || !file.ContainerExists || file.HostMTime != 200 || file.ContainerMTime != 100 || !file.HostNewer || file.ContainerNewer {
		t.Fatalf("running credentials = %#v", running)
	}
}

func TestLXDInspectionCredentialProbeIncludesDynamicDirectoryFiles(t *testing.T) {
	hostDirectory := t.TempDir()
	hostPath := filepath.Join(hostDirectory, "host.json")
	if err := os.WriteFile(hostPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	hostTime := time.Unix(100, 0)
	if err := os.Chtimes(hostPath, hostTime, hostTime); err != nil {
		t.Fatal(err)
	}
	containerDirectory := "/root/.future/credentials"
	runner := &lxdinspectionRecordingRunner{responses: map[string]lxdinspectionResponse{
		"exec c1 -- find " + containerDirectory + " -mindepth 1 -maxdepth 1 -type f -printf %f\\n": {
			output: "container.json\nhost.json\n../unsafe\n",
		},
		"exec c1 -- stat -c %Y " + containerDirectory + "/container.json": {output: "200\n"},
		"exec c1 -- stat -c %Y " + containerDirectory + "/host.json":      {output: "90\n"},
	}}
	catalog := profiles.NewCatalog([]harnessprovisioning.Profile{{
		ID: "future-agent",
		Credentials: harnessprovisioning.CredentialSpec{
			Name: "future-agent",
			Directory: &harnessprovisioning.CredentialDirectory{
				HostPath: hostDirectory, ContainerPath: containerDirectory,
			},
		},
	}})
	adapter := lxdinspection.NewAdapter(runner, catalog)

	running := adapter.InspectCredentials(context.Background(), "c1", project.ContainerStateRunning)
	if len(running) != 1 || len(running[0].Files) != 2 {
		t.Fatalf("running directory credentials = %#v", running)
	}
	if got := running[0].Files[0]; filepath.Base(got.HostPath) != "container.json" || !got.ContainerExists || !got.ContainerNewer {
		t.Fatalf("container-only credential = %#v", got)
	}
	if got := running[0].Files[1]; filepath.Base(got.HostPath) != "host.json" || !got.HostExists || !got.ContainerExists || !got.HostNewer {
		t.Fatalf("shared credential = %#v", got)
	}

	runner.calls = nil
	stopped := adapter.InspectCredentials(context.Background(), "c1", project.ContainerStateStopped)
	if len(runner.calls) != 0 {
		t.Fatalf("stopped directory probe executed guest commands: %v", runner.calls)
	}
	if len(stopped) != 1 || len(stopped[0].Files) != 1 || filepath.Base(stopped[0].Files[0].HostPath) != "host.json" {
		t.Fatalf("stopped directory credentials = %#v", stopped)
	}
}

func TestLXDInspectionCredentialProbeEncodesAnEmptyDirectoryAsAnArray(t *testing.T) {
	hostDirectory := t.TempDir()
	containerDirectory := "/root/.future/credentials"
	runner := &lxdinspectionRecordingRunner{responses: map[string]lxdinspectionResponse{
		"exec c1 -- find " + containerDirectory + " -mindepth 1 -maxdepth 1 -type f -printf %f\\n": {},
	}}
	catalog := profiles.NewCatalog([]harnessprovisioning.Profile{{
		ID: "future-agent",
		Credentials: harnessprovisioning.CredentialSpec{
			Name: "future-agent",
			Directory: &harnessprovisioning.CredentialDirectory{
				HostPath: hostDirectory, ContainerPath: containerDirectory,
			},
		},
	}})
	adapter := lxdinspection.NewAdapter(runner, catalog)

	bundles := adapter.InspectCredentials(context.Background(), "c1", project.ContainerStateRunning)
	if len(bundles) != 1 || bundles[0].Files == nil || len(bundles[0].Files) != 0 {
		t.Fatalf("empty directory credentials = %#v", bundles)
	}
	encoded, err := json.Marshal(bundles)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"files":[]`) {
		t.Fatalf("empty directory credentials JSON = %s", encoded)
	}
}
