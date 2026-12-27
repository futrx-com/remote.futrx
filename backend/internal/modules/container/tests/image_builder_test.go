package tests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service/image"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// imageBuilderName is the throwaway builder container the image workflow
// launches, deletes, and publishes from.
const imageBuilderName = "futrx-remote-dev-builder"

// imageIPv4EgressProbe is the script the builder runs to check IPv4 egress
// before any install stage.
const imageIPv4EgressProbe = `for endpoint in 1.1.1.1 9.9.9.9 8.8.8.8; do
    timeout 8 bash -c "exec 3<>/dev/tcp/${endpoint}/443" 2>/dev/null && exit 0
done
exit 1`

// imageRuntimeResponse is the output and error a recorded runtime call
// returns.
type imageRuntimeResponse struct {
	output string
	err    error
}

// imageRecordingRuntime records the image workflow's runtime operations in
// order and answers each with a configured response.
type imageRecordingRuntime struct {
	available       bool
	events          []string
	launchResponse  imageRuntimeResponse
	scriptResponses []imageRuntimeResponse
	beforeScript    func()
	stopResponse    imageRuntimeResponse
	publishResponse imageRuntimeResponse
}

func (r *imageRecordingRuntime) Available() bool {
	r.events = append(r.events, "available")
	return r.available
}

func (r *imageRecordingRuntime) DeleteContainer(_ context.Context, containerName string) (string, error) {
	r.events = append(r.events, "delete "+containerName)
	return "", nil
}

func (r *imageRecordingRuntime) LaunchContainer(_ context.Context, sourceImage, containerName string) (string, error) {
	r.events = append(r.events, "launch "+sourceImage+" "+containerName)
	return r.launchResponse.output, r.launchResponse.err
}

func (r *imageRecordingRuntime) ExecuteScript(_ context.Context, containerName, script string) (string, error) {
	responseIndex := 0
	for _, event := range r.events {
		if strings.HasPrefix(event, "script ") {
			responseIndex++
		}
	}
	r.events = append(r.events, "script "+containerName+" "+script)
	if r.beforeScript != nil {
		r.beforeScript()
	}
	if responseIndex >= len(r.scriptResponses) {
		return "", nil
	}
	response := r.scriptResponses[responseIndex]
	return response.output, response.err
}

func (r *imageRecordingRuntime) StopContainer(_ context.Context, containerName string) (string, error) {
	r.events = append(r.events, "stop "+containerName)
	return r.stopResponse.output, r.stopResponse.err
}

func (r *imageRecordingRuntime) PublishImage(_ context.Context, containerName, alias, description, fingerprint string) (string, error) {
	if fingerprint != image.Fingerprint() {
		return "", errors.New("published without the recipe fingerprint")
	}
	r.events = append(r.events, "publish "+containerName+" "+alias+" "+description)
	return r.publishResponse.output, r.publishResponse.err
}

// imageRecordingProfileSource serves fixed profiles and counts snapshots.
type imageRecordingProfileSource struct {
	profiles  []harnessprovisioning.Profile
	snapshots int
}

func (s *imageRecordingProfileSource) Snapshot() []harnessprovisioning.Profile {
	s.snapshots++
	return append([]harnessprovisioning.Profile(nil), s.profiles...)
}

// imageConfiguredProfiles returns one npm-installed agent profile.
func imageConfiguredProfiles() []harnessprovisioning.Profile {
	return []harnessprovisioning.Profile{{
		ID: "alpha",
		CLI: harnessprovisioning.CLISpec{
			ImageLabel:  "alpha-cli",
			Binary:      "alpha",
			PackageName: "@example/alpha",
			Version:     "1.2.3",
		},
	}}
}

// imageBuilder returns a builder over runtime and profileSource with the
// given network timing and no progress reporter.
func imageBuilder(
	runtime image.Runtime,
	profileSource image.ProfileSource,
	timing image.Timing,
) *image.Builder {
	return image.NewBuilder(runtime, profileSource, nil).WithTiming(timing)
}

// imageAssertEvents fails t unless got matches want exactly.
func imageAssertEvents(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("events:\n got: %q\nwant: %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event %d:\n got: %q\nwant: %q", i, got[i], want[i])
		}
	}
}

func TestImageBuildPreservesImageWorkflowOrder(t *testing.T) {
	runtime := &imageRecordingRuntime{available: true}
	profileSource := &imageRecordingProfileSource{profiles: imageConfiguredProfiles()}
	builder := imageBuilder(runtime, profileSource, image.Timing{
		NetworkTimeout: 90 * time.Second,
		NetworkPoll:    2 * time.Second,
	})

	if err := builder.Build(context.Background(), ""); err != nil {
		t.Fatalf("Build: %v", err)
	}
	installScript, err := image.InstallScript(profileSource.profiles)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"available",
		"delete " + imageBuilderName,
		"launch " + image.SourceImage + " " + imageBuilderName,
		"script " + imageBuilderName + " " + imageIPv4EgressProbe,
		"script " + imageBuilderName + " " + installScript,
		"stop " + imageBuilderName,
		"publish " + imageBuilderName + " " + image.Alias + " futrx remote dev base: ubuntu 24.04 + node " + harnessprovisioning.MustPin("NODE_MAJOR") + " + alpha-cli",
		"delete " + imageBuilderName,
	}
	imageAssertEvents(t, runtime.events, want)
	if profileSource.snapshots != 1 {
		t.Fatalf("profile snapshots = %d, want 1", profileSource.snapshots)
	}
}

func TestImageBuildStopsBeforeAnyStageWhenContainerHasNoIPv4Egress(t *testing.T) {
	runtime := &imageRecordingRuntime{
		available: true,
		scriptResponses: []imageRuntimeResponse{
			{output: "", err: errors.New("exit 1")}, // IPv4 egress probe
		},
	}
	builder := imageBuilder(
		runtime,
		&imageRecordingProfileSource{profiles: imageConfiguredProfiles()},
		image.Timing{},
	)

	err := builder.Build(context.Background(), "")
	if err == nil {
		t.Fatal("Build succeeded, want an IPv4 egress failure")
	}
	// The message has to leave the operator somewhere to go: this failure used
	// to surface as a curl timeout against github.com four stages later, and
	// then as a confident accusation against a Docker that was not installed.
	for _, want := range []string{"no IPv4 egress", "ip_forward", "ipv4.nat", "iptables-legacy"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}
	for _, event := range runtime.events {
		if strings.HasPrefix(event, "stop ") || strings.HasPrefix(event, "publish ") {
			t.Fatalf("build ran install stages despite no IPv4 egress: %q", runtime.events)
		}
	}
	if len(runtime.events) == 0 || runtime.events[len(runtime.events)-1] != "delete "+imageBuilderName {
		t.Fatalf("events = %q; the builder container was not cleaned up", runtime.events)
	}
}

func TestImageBuildPreservesErrorOutputAndDeferredCleanup(t *testing.T) {
	runtime := &imageRecordingRuntime{
		available: true,
		scriptResponses: []imageRuntimeResponse{
			{}, // IPv4 egress probe
			{output: strings.Repeat("x", 2001), err: errors.New("exit 1")}, // install script
		},
	}
	builder := imageBuilder(
		runtime,
		&imageRecordingProfileSource{profiles: imageConfiguredProfiles()},
		image.Timing{NetworkTimeout: 90 * time.Second, NetworkPoll: 2 * time.Second},
	)

	err := builder.Build(context.Background(), "custom-alias")
	wantErr := "install script: exit 1; output: ..." + strings.Repeat("x", 2000)
	if err == nil || err.Error() != wantErr {
		t.Fatalf("Build error = %v, want %q", err, wantErr)
	}
	if len(runtime.events) < 2 || runtime.events[len(runtime.events)-1] != "delete "+imageBuilderName {
		t.Fatalf("events = %q; deferred cleanup did not run", runtime.events)
	}
}

func TestImageBuildUnavailablePreservesErrorAndDoesNotMutateRuntime(t *testing.T) {
	runtime := &imageRecordingRuntime{}
	builder := image.NewBuilder(
		runtime,
		&imageRecordingProfileSource{profiles: imageConfiguredProfiles()},
		nil,
	)

	err := builder.Build(context.Background(), "custom-alias")
	const want = "lxc CLI not found on PATH - install LXD on the host first"
	if err == nil || err.Error() != want {
		t.Fatalf("Build error = %v, want %q", err, want)
	}
	imageAssertEvents(t, runtime.events, []string{"available"})
}

func TestImageBuildWaitsForIPv4EgressInsteadOfFailingOnABootingContainer(t *testing.T) {
	// A container that has not finished DHCP yet fails the probe instantly with
	// ENETUNREACH. That is the overwhelmingly common case on a fresh launch, and
	// a single probe after a fixed warmup turned it into a failed build that
	// blamed the host firewall.
	runtime := &imageRecordingRuntime{
		available: true,
		scriptResponses: []imageRuntimeResponse{
			{output: "", err: errors.New("exit 1")}, // no route yet
			{output: "", err: errors.New("exit 1")}, // still no route
		},
	}
	builder := imageBuilder(
		runtime,
		&imageRecordingProfileSource{profiles: imageConfiguredProfiles()},
		image.Timing{NetworkTimeout: 90 * time.Second},
	)

	if err := builder.Build(context.Background(), ""); err != nil {
		t.Fatalf("Build: %v", err)
	}

	probes := 0
	for _, event := range runtime.events {
		if strings.Contains(event, imageIPv4EgressProbe) {
			probes++
		}
	}
	if probes != 3 {
		t.Fatalf("egress probes = %d, want 3 (two failures then success)", probes)
	}
	if !strings.Contains(strings.Join(runtime.events, "\n"), "publish ") {
		t.Fatalf("build did not continue past the probe: %q", runtime.events)
	}
}

func TestImageBuildStopsWaitingForIPv4EgressWhenTheBuildIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runtime := &imageRecordingRuntime{
		available:       true,
		scriptResponses: []imageRuntimeResponse{{output: "", err: errors.New("exit 1")}},
		// The build is canceled while the first egress probe runs.
		beforeScript: cancel,
	}
	builder := imageBuilder(
		runtime,
		&imageRecordingProfileSource{profiles: imageConfiguredProfiles()},
		image.Timing{NetworkTimeout: 90 * time.Second, NetworkPoll: 2 * time.Second},
	)

	if err := builder.Build(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("Build error = %v, want context.Canceled", err)
	}
	probes := 0
	for _, event := range runtime.events {
		if strings.HasPrefix(event, "script ") {
			if !strings.Contains(event, imageIPv4EgressProbe) {
				t.Fatalf("build ran the install script after cancellation: %q", runtime.events)
			}
			probes++
		}
	}
	if probes != 1 {
		t.Fatalf("egress probes = %d, want 1: a canceled build must not keep polling", probes)
	}
}
