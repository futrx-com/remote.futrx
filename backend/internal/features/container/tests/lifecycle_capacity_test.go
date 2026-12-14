package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

func TestLifecycleCheckCapacityComparesFreeSpaceWithTheImagePlusHeadroom(t *testing.T) {
	const image = 3 << 30
	// headroom is what the service asks for beyond the base image.
	const headroom = 2 << 30
	tests := []struct {
		name    string
		runtime lifecycleRecordingRuntime
		wantErr bool
		wantMsg string
	}{
		{name: "enough", runtime: lifecycleRecordingRuntime{available: true, free: image + headroom, imageSize: image}},
		{
			name:    "just short",
			runtime: lifecycleRecordingRuntime{available: true, free: image + headroom - 1, imageSize: image},
			wantErr: true,
			wantMsg: "a new project needs about 5.0 GiB",
		},
		{
			name:    "short",
			runtime: lifecycleRecordingRuntime{available: true, free: 1 << 30, imageSize: image},
			wantErr: true,
			wantMsg: `1.0 GiB free in LXD storage pool "default", a new project needs about 5.0 GiB`,
		},
		{name: "pool unmeasurable", runtime: lifecycleRecordingRuntime{available: true, spaceErr: errors.New("no pool")}},
		{name: "image unmeasurable", runtime: lifecycleRecordingRuntime{available: true, free: 1, imageErr: errors.New("no alias")}},
		{name: "lxc unavailable", runtime: lifecycleRecordingRuntime{available: false}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var events []string
			runtime := test.runtime
			runtime.events = &events

			err := lifecycleNewService(&runtime, &events).CheckCapacity(context.Background())
			if !test.wantErr {
				if err != nil {
					t.Fatalf("CheckCapacity() error = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, project.ErrInsufficientStorage) {
				t.Fatalf("CheckCapacity() error = %v, want ErrInsufficientStorage", err)
			}
			if !strings.Contains(err.Error(), test.wantMsg) {
				t.Fatalf("CheckCapacity() error = %q, want it to contain %q", err, test.wantMsg)
			}
		})
	}
}

func TestLifecycleCheckCapacityMeasuresTheConfiguredImage(t *testing.T) {
	var events []string
	runtime := &lifecycleRecordingRuntime{events: &events, available: true, free: 100 << 30, imageSize: 1 << 30}

	if err := lifecycleNewService(runtime, &events).CheckCapacity(context.Background()); err != nil {
		t.Fatalf("CheckCapacity() error = %v", err)
	}
	if !strings.Contains(strings.Join(events, "\n"), "runtime image size local:remote-base") {
		t.Fatalf("events = %q, want the service image measured", events)
	}
}
