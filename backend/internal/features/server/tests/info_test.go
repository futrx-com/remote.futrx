package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/transport"
)

// infoContextKey marks the context a request passes to the collector.
type infoContextKey struct{}

// fakeCollector stands in for integration/hostinfo. It returns snapshot and
// records what it was asked.
type fakeCollector struct {
	snapshot service.Snapshot
	calls    int
	now      time.Time
	marker   any
}

func (c *fakeCollector) Collect(ctx context.Context, now time.Time) service.Snapshot {
	c.calls++
	c.now = now
	c.marker = ctx.Value(infoContextKey{})
	return c.snapshot
}

// newInfoService builds the service for server info alone.
func newInfoService(collector service.HostCollector) *service.Service {
	config := service.Config{Version: "0.30.1", DataDir: "/var/lib/remote", WorkspaceRoot: "/workspace"}
	return service.New(config, nil, nil, nil, collector, nil, nil)
}

// fullSnapshot sets every field the host collector reports.
func fullSnapshot() service.Snapshot {
	usage, load1, load5, load15 := 31.5, 0.5, 0.25, 0.125
	return service.Snapshot{
		Host: service.HostInfo{
			Hostname:     "parent-1",
			OS:           "linux",
			Platform:     "Debian GNU/Linux 13 (trixie)",
			Architecture: "amd64",
			Kernel:       "6.12.0",
			UptimeSec:    3600,
			BootedAt:     1700000000,
			GoVersion:    "go1.25.13",
			// The service owns these four; whatever the collector says is
			// replaced.
			ServiceUptimeSec: 999,
			AppVersion:       "collector",
			DataPath:         "/collector",
			WorkspacePath:    "/collector",
		},
		CPU: service.CPUInfo{
			LogicalCores: 8, Model: "AMD EPYC 7B13", UsagePercent: &usage,
			LoadAverage1: &load1, LoadAverage5: &load5, LoadAverage15: &load15,
		},
		Memory: service.MemoryInfo{
			TotalBytes: 1, UsedBytes: 2, AvailableBytes: 3, FreeBytes: 4, CachedBytes: 5,
			BuffersBytes: 6, UsagePercent: 7.5, SwapTotalBytes: 8, SwapUsedBytes: 9, SwapFreeBytes: 10,
		},
		Storage: service.StorageInfo{
			TotalBytes: 100, UsedBytes: 40, AvailableBytes: 60, UsagePercent: 40,
			Mounts: []service.StorageMount{{
				Device: "/dev/sda1", MountPath: "/", Filesystem: "ext4",
				TotalBytes: 100, UsedBytes: 40, AvailableBytes: 60, UsagePercent: 40,
			}},
		},
		Network: service.NetworkInfo{
			ReceivedBytes: 7, SentBytes: 9,
			Interfaces: []service.NetworkInterface{{
				Name: "eth0", MTU: 1500, HardwareAddr: "aa:bb:cc:dd:ee:ff", Addresses: []string{"10.0.0.2/24"},
				ReceivedBytes: 7, SentBytes: 9, Loopback: false, Up: true,
			}},
		},
		Process: service.ProcessInfo{
			PID: 42, Goroutines: 12, OpenFileHandles: 30,
			AllocatedBytes: 1000, HeapInUseBytes: 2000, SystemMemoryBytes: 3000,
		},
	}
}

func TestInfoStampsTheSnapshotWithTheRunningProcess(t *testing.T) {
	collector := &fakeCollector{snapshot: fullSnapshot()}
	svc := newInfoService(collector)
	ctx := context.WithValue(context.Background(), infoContextKey{}, "request")

	before := time.Now().Unix()
	info := svc.Info(ctx, member)
	after := time.Now().Unix()

	if collector.calls != 1 || collector.marker != "request" {
		t.Fatalf("collector calls = %d with context %v, want one with the request's", collector.calls, collector.marker)
	}
	if info.CollectedAt < before || info.CollectedAt > after || info.CollectedAt != collector.now.Unix() {
		t.Fatalf("collectedAt = %d, collector asked at %d, want the same time in [%d, %d]",
			info.CollectedAt, collector.now.Unix(), before, after)
	}
	host := info.Host
	if host.AppVersion != "0.30.1" || host.DataPath != "/var/lib/remote" || host.WorkspacePath != "/workspace" {
		t.Fatalf("host = %+v, want the running version and folders", host)
	}
	if host.ServiceUptimeSec < 0 || host.ServiceUptimeSec > after-before+1 {
		t.Fatalf("service uptime = %d, want the time since the service was built", host.ServiceUptimeSec)
	}
	want := fullSnapshot()
	want.Host = info.Host
	got := service.Snapshot{
		Host: info.Host, CPU: info.CPU, Memory: info.Memory,
		Storage: info.Storage, Network: info.Network, Process: info.Process,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("info = %+v, want the collector's snapshot %+v", got, want)
	}
}

// newInfoMux mounts the handler over a service whose host reports snapshot.
func newInfoMux(collector *fakeCollector) *http.ServeMux {
	mux := http.NewServeMux()
	transport.New(newInfoService(collector)).RegisterRoutes(mux)
	return mux
}

func TestInfoRouteAnswersEverySignedInUser(t *testing.T) {
	for _, caller := range []coreaccess.Caller{member, admin} {
		collector := &fakeCollector{snapshot: fullSnapshot()}
		recorder := serve(newInfoMux(collector), &caller, http.MethodGet, "/api/server/info", "")
		if recorder.Code != http.StatusOK || collector.calls != 1 {
			t.Fatalf("%s: GET = %d %s after %d collections, want 200 after one",
				caller.Email, recorder.Code, recorder.Body, collector.calls)
		}
		if got := recorder.Header().Get("Content-Type"); got != "application/json" {
			t.Fatalf("%s: content type = %q", caller.Email, got)
		}
	}
}

func TestInfoRouteKeepsItsJSONShape(t *testing.T) {
	for _, tc := range []struct {
		name     string
		snapshot service.Snapshot
		want     string
	}{
		{
			name:     "every field",
			snapshot: fullSnapshot(),
			want: `{
				"host": {
					"hostname": "parent-1", "os": "linux", "platform": "Debian GNU/Linux 13 (trixie)",
					"architecture": "amd64", "kernel": "6.12.0", "uptimeSec": 3600, "bootedAt": 1700000000,
					"serviceUptimeSec": 0, "appVersion": "0.30.1", "goVersion": "go1.25.13",
					"dataPath": "/var/lib/remote", "workspacePath": "/workspace"
				},
				"cpu": {
					"logicalCores": 8, "model": "AMD EPYC 7B13", "usagePercent": 31.5,
					"loadAverage1": 0.5, "loadAverage5": 0.25, "loadAverage15": 0.125
				},
				"memory": {
					"totalBytes": 1, "usedBytes": 2, "availableBytes": 3, "freeBytes": 4, "cachedBytes": 5,
					"buffersBytes": 6, "usagePercent": 7.5, "swapTotalBytes": 8, "swapUsedBytes": 9, "swapFreeBytes": 10
				},
				"storage": {
					"totalBytes": 100, "usedBytes": 40, "availableBytes": 60, "usagePercent": 40,
					"mounts": [{
						"device": "/dev/sda1", "mountPath": "/", "filesystem": "ext4",
						"totalBytes": 100, "usedBytes": 40, "availableBytes": 60, "usagePercent": 40
					}]
				},
				"network": {
					"receivedBytes": 7, "sentBytes": 9,
					"interfaces": [{
						"name": "eth0", "mtu": 1500, "hardwareAddress": "aa:bb:cc:dd:ee:ff",
						"addresses": ["10.0.0.2/24"], "receivedBytes": 7, "sentBytes": 9,
						"loopback": false, "up": true
					}]
				},
				"process": {
					"pid": 42, "goroutines": 12, "openFileHandles": 30,
					"allocatedBytes": 1000, "heapInUseBytes": 2000, "systemMemoryBytes": 3000
				}
			}`,
		},
		{
			name: "nothing collected",
			want: `{
				"host": {
					"hostname": "", "os": "", "architecture": "", "serviceUptimeSec": 0,
					"appVersion": "0.30.1", "goVersion": "", "dataPath": "/var/lib/remote", "workspacePath": "/workspace"
				},
				"cpu": {"logicalCores": 0},
				"memory": {
					"totalBytes": 0, "usedBytes": 0, "availableBytes": 0, "freeBytes": 0, "cachedBytes": 0,
					"buffersBytes": 0, "usagePercent": 0, "swapTotalBytes": 0, "swapUsedBytes": 0, "swapFreeBytes": 0
				},
				"storage": {"totalBytes": 0, "usedBytes": 0, "availableBytes": 0, "usagePercent": 0, "mounts": null},
				"network": {"receivedBytes": 0, "sentBytes": 0, "interfaces": null},
				"process": {"pid": 0, "goroutines": 0, "allocatedBytes": 0, "heapInUseBytes": 0, "systemMemoryBytes": 0}
			}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := serve(newInfoMux(&fakeCollector{snapshot: tc.snapshot}), &member, http.MethodGet, "/api/server/info", "")
			var got map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode %s: %v", recorder.Body, err)
			}
			if _, ok := got["collectedAt"].(float64); !ok {
				t.Fatalf("collectedAt missing from %s", recorder.Body)
			}
			delete(got, "collectedAt")
			// The service's own uptime is whole seconds since it was built.
			host := got["host"].(map[string]any)
			if uptime := host["serviceUptimeSec"].(float64); uptime > 1 {
				t.Fatalf("serviceUptimeSec = %v", uptime)
			}
			host["serviceUptimeSec"] = float64(0)
			var want map[string]any
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("body = %s,\nwant %s", recorder.Body, tc.want)
			}
		})
	}
}

func TestInfoRouteRefusals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		signed  bool
		method  string
		want    int
		message string
	}{
		{"not signed in", false, http.MethodGet, http.StatusUnauthorized, "authentication required"},
		{"wrong method", true, http.MethodPost, http.StatusMethodNotAllowed, "method not allowed"},
		{"wrong method, not signed in", false, http.MethodPut, http.StatusMethodNotAllowed, "method not allowed"},
	} {
		collector := &fakeCollector{}
		caller := &member
		if !tc.signed {
			caller = nil
		}
		recorder := serve(newInfoMux(collector), caller, tc.method, "/api/server/info", "")
		if recorder.Code != tc.want || errorMessage(t, recorder) != tc.message {
			t.Errorf("%s: %s = %d %s, want %d %q", tc.name, tc.method, recorder.Code, recorder.Body, tc.want, tc.message)
		}
		if collector.calls != 0 {
			t.Errorf("%s: the host was read for a refused request", tc.name)
		}
	}
}
