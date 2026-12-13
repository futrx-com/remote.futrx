package inspection

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

var _ projectservice.ContainerInspector = (*Service)(nil)

func TestInspectScopesProbesByContainerState(t *testing.T) {
	tests := []struct {
		name       string
		state      projectservice.ContainerState
		wantEvents []string
	}{
		{
			name:       "missing",
			state:      project.ContainerStateMissing,
			wantEvents: []string{"state:c1"},
		},
		{
			name:  "stopped",
			state: project.ContainerStateStopped,
			wantEvents: []string{
				"state:c1",
				"configuration:c1",
				"credentials:c1:STOPPED",
			},
		},
		{
			name:  "frozen",
			state: project.ContainerStateFrozen,
			wantEvents: []string{
				"state:c1",
				"configuration:c1",
				"credentials:c1:FROZEN",
			},
		},
		{
			name:  "running",
			state: project.ContainerStateRunning,
			wantEvents: []string{
				"state:c1",
				"configuration:c1",
				"runtime:c1",
				"guest:c1",
				"agents:c1",
				"credentials:c1:RUNNING",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []string{}
			probes := &recordingProbes{events: &events}
			service := NewService(Dependencies{
				States:        recordingStateReader{events: &events, state: tt.state},
				Configuration: probes,
				Runtime:       probes,
				Guest:         probes,
				Agents:        probes,
				Credentials:   probes,
			})

			got, err := service.Inspect(context.Background(), "c1")
			if err != nil {
				t.Fatalf("Inspect() error = %v", err)
			}
			if !reflect.DeepEqual(events, tt.wantEvents) {
				t.Fatalf("events = %v, want %v", events, tt.wantEvents)
			}
			if got.Name != "c1" || got.State != tt.state {
				t.Fatalf("snapshot identity = %#v", got)
			}
			assertStateScopedOutput(t, got, tt.state)
		})
	}
}

func TestInspectReturnsStateErrorBeforeProbing(t *testing.T) {
	wantErr := errors.New("state unavailable")
	events := []string{}
	probes := &recordingProbes{events: &events}
	service := NewService(Dependencies{
		States:        recordingStateReader{events: &events, err: wantErr},
		Configuration: probes,
		Runtime:       probes,
		Guest:         probes,
		Agents:        probes,
		Credentials:   probes,
	})

	got, err := service.Inspect(context.Background(), "c1")
	if !errors.Is(err, wantErr) {
		t.Fatalf("Inspect() error = %v, want %v", err, wantErr)
	}
	if want := []string{"state:c1"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	if want := (projectservice.ContainerInspect{Name: "c1"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot = %#v, want name-only snapshot", got)
	}
}

func assertStateScopedOutput(
	t *testing.T,
	got projectservice.ContainerInspect,
	state projectservice.ContainerState,
) {
	t.Helper()
	if state == project.ContainerStateMissing {
		if got.Image != "" || got.PID != 0 || got.OS != nil || got.AuthBundles != nil {
			t.Fatalf("missing-container snapshot contains probed fields: %#v", got)
		}
		return
	}
	if got.Image != "ubuntu" || len(got.AuthBundles) != 1 {
		t.Fatalf("existing-container fields = %#v", got)
	}
	if state != project.ContainerStateRunning {
		if got.PID != 0 || got.OS != nil || got.Disks != nil || got.Claude.Installed {
			t.Fatalf("non-running snapshot contains live fields: %#v", got)
		}
		return
	}
	if got.PID != 42 || got.OS == nil || got.OS.Hostname != "guest" || len(got.Disks) != 1 || !got.Claude.Installed {
		t.Fatalf("running-container fields = %#v", got)
	}
}

type recordingStateReader struct {
	events *[]string
	state  projectservice.ContainerState
	err    error
}

func (r recordingStateReader) State(_ context.Context, containerName string) (projectservice.ContainerState, error) {
	*r.events = append(*r.events, "state:"+containerName)
	return r.state, r.err
}

type recordingProbes struct {
	events *[]string
}

func (p *recordingProbes) InspectConfiguration(
	_ context.Context,
	containerName string,
	out *projectservice.ContainerInspect,
) {
	*p.events = append(*p.events, "configuration:"+containerName)
	out.Image = "ubuntu"
}

func (p *recordingProbes) InspectRuntime(
	_ context.Context,
	containerName string,
	out *projectservice.ContainerInspect,
) {
	*p.events = append(*p.events, "runtime:"+containerName)
	out.PID = 42
}

func (p *recordingProbes) InspectGuest(
	_ context.Context,
	containerName string,
) (*projectservice.OSInfo, []projectservice.DiskUsage) {
	*p.events = append(*p.events, "guest:"+containerName)
	return &projectservice.OSInfo{Hostname: "guest"}, []projectservice.DiskUsage{{MountPath: "/"}}
}

func (p *recordingProbes) InspectAgents(
	_ context.Context,
	containerName string,
) []projectservice.AgentContainerStatus {
	*p.events = append(*p.events, "agents:"+containerName)
	return []projectservice.AgentContainerStatus{{ID: "claude", Installed: true}}
}

func (p *recordingProbes) InspectCredentials(
	_ context.Context,
	containerName string,
	state projectservice.ContainerState,
) []projectservice.AuthBundleStatus {
	*p.events = append(*p.events, "credentials:"+containerName+":"+string(state))
	return []projectservice.AuthBundleStatus{{Name: "claude"}}
}
