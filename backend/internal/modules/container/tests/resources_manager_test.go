package tests

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/resources"
)

// resourcesNICDevice is the network device the managed profile defines.
const resourcesNICDevice = "eth0"

// resourcesFakeRunner records LXD calls and answers each from responses,
// keyed by the space-joined arguments.
type resourcesFakeRunner struct {
	responses map[string]resourcesFakeResponse
	calls     []string
}

// resourcesFakeResponse is one canned LXD answer.
type resourcesFakeResponse struct {
	out string
	err error
}

func (f *resourcesFakeRunner) Available() bool { return true }

func (f *resourcesFakeRunner) Run(_ context.Context, args ...string) (string, error) {
	key := strings.Join(args, " ")
	f.calls = append(f.calls, key)
	r := f.responses[key]
	return r.out, r.err
}

func (f *resourcesFakeRunner) RunStdin(ctx context.Context, _ io.Reader, args ...string) (string, error) {
	return f.Run(ctx, args...)
}

// called returns the recorded calls that start with prefix.
func (f *resourcesFakeRunner) called(prefix string) []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// resourcesNICGet is the command that reads one setting of the profile's
// network device.
func resourcesNICGet(key string) string {
	return "profile device get " + resources.ProfileName + " " + resourcesNICDevice + " " + key
}

// resourcesConvergedNIC answers every network device read with the desired
// value.
func resourcesConvergedNIC(responses map[string]resourcesFakeResponse) {
	for _, kv := range resources.NICConfig() {
		responses[resourcesNICGet(kv[0])] = resourcesFakeResponse{out: kv[1] + "\n"}
	}
}

// resourcesConvergedProfile answers every profile key read with the desired
// value.
func resourcesConvergedProfile(responses map[string]resourcesFakeResponse) {
	for _, kv := range resources.ProfileConfig() {
		responses["profile get "+resources.ProfileName+" "+kv[0]] = resourcesFakeResponse{out: kv[1] + "\n"}
	}
}

func TestResourcesEnsureCreatesProfileAndAttaches(t *testing.T) {
	runner := &resourcesFakeRunner{responses: map[string]resourcesFakeResponse{
		"profile show " + resources.ProfileName: {err: errors.New("not found")},
		"config show c1":                        {out: "profiles:\n- default\n"},
		resourcesNICGet("network"):              {out: "Error: Device doesn't exist", err: errors.New("exit status 1")},
	}}

	if err := resources.NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	if got := runner.called("profile create"); len(got) != 1 {
		t.Fatalf("expected one profile create, got %v", got)
	}
	if got := runner.called("profile set"); len(got) != len(resources.ProfileConfig()) {
		t.Fatalf("expected %d profile set calls, got %v", len(resources.ProfileConfig()), got)
	}
	if got := runner.called("profile add c1"); len(got) != 1 {
		t.Fatalf("expected profile add, got %v", got)
	}
	want := "profile device add " + resources.ProfileName + " eth0 nic network=lxdbr0 name=eth0 security.port_isolation=true"
	if got := runner.called("profile device add"); !slices.Equal(got, []string{want}) {
		t.Fatalf("the profile must add an isolated eth0 replacing the default profile's: got %v", got)
	}
}

func TestResourcesEnsureConvergedIsReadOnly(t *testing.T) {
	responses := map[string]resourcesFakeResponse{
		"profile show " + resources.ProfileName: {out: "name: " + resources.ProfileName},
		"config show c1":                        {out: "profiles:\n- default\n- " + resources.ProfileName + "\n"},
	}
	resourcesConvergedProfile(responses)
	resourcesConvergedNIC(responses)
	runner := &resourcesFakeRunner{responses: responses}

	if err := resources.NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	for _, mutating := range []string{"profile create", "profile set", "profile add", "profile device add", "profile device set"} {
		if got := runner.called(mutating); len(got) != 0 {
			t.Fatalf("converged state must not mutate; got %v", got)
		}
	}
}

func TestResourcesEnsureRepairsDriftedKey(t *testing.T) {
	responses := map[string]resourcesFakeResponse{
		"profile show " + resources.ProfileName: {out: "name: " + resources.ProfileName},
		"config show c1":                        {out: "profiles:\n- default\n- " + resources.ProfileName + "\n"},
	}
	resourcesConvergedProfile(responses)
	// One key drifted (hand-edited profile).
	responses["profile get "+resources.ProfileName+" limits.memory"] = resourcesFakeResponse{out: "16GiB\n"}
	runner := &resourcesFakeRunner{responses: responses}

	if err := resources.NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	got := runner.called("profile set")
	if len(got) != 1 || !strings.Contains(got[0], "limits.memory 4GiB") {
		t.Fatalf("expected exactly the drifted key to be reset, got %v", got)
	}
}

func TestResourcesSetLimitsAppliesContainerOverrides(t *testing.T) {
	runner := &resourcesFakeRunner{responses: map[string]resourcesFakeResponse{}}

	if err := resources.NewManager(runner).SetLimits(context.Background(), "c1", "4", "8GiB", "40GiB"); err != nil {
		t.Fatalf("SetLimits: %v", err)
	}

	want := []string{
		"config set c1 limits.cpu 4",
		"config set c1 limits.memory 8GiB",
		"config device override c1 root size=40GiB",
	}
	if !slices.Equal(runner.calls, want) {
		t.Fatalf("calls:\n got: %q\nwant: %q", runner.calls, want)
	}
}

func TestResourcesSetLimitsClearsContainerOverrides(t *testing.T) {
	runner := &resourcesFakeRunner{responses: map[string]resourcesFakeResponse{}}

	if err := resources.NewManager(runner).SetLimits(context.Background(), "c1", "", "", ""); err != nil {
		t.Fatalf("SetLimits: %v", err)
	}

	want := []string{
		"config unset c1 limits.cpu",
		"config unset c1 limits.memory",
		"config device unset c1 root size",
	}
	if !slices.Equal(runner.calls, want) {
		t.Fatalf("calls:\n got: %q\nwant: %q", runner.calls, want)
	}
}

func TestResourcesSetLimitsAcceptsBlankFieldsWithoutOverrides(t *testing.T) {
	failed := errors.New("exit status 1")
	for name, responses := range map[string]map[string]resourcesFakeResponse{
		"LXD 5.21": {
			"config unset c1 limits.cpu":       {out: "Error: Can't unset key 'limits.cpu', it's not currently set", err: failed},
			"config device unset c1 root size": {out: `Error: Device "root" from profile(s) ["default"] cannot be modified for individual instance "c1": Override device or modify profile instead`, err: failed},
		},
		"newer LXD": {
			"config unset c1 limits.cpu":       {out: `Error: Cannot unset key "limits.cpu", it's not currently set`, err: failed},
			"config device unset c1 root size": {out: "Error: Device doesn't exist", err: failed},
		},
	} {
		t.Run(name, func(t *testing.T) {
			runner := &resourcesFakeRunner{responses: responses}
			if err := resources.NewManager(runner).SetLimits(context.Background(), "c1", "", "8GiB", ""); err != nil {
				t.Fatalf("SetLimits: %v", err)
			}
			if got := runner.called("config set"); !slices.Equal(got, []string{"config set c1 limits.memory 8GiB"}) {
				t.Fatalf("a blank CPU must not stop the memory limit: got %v", got)
			}
		})
	}
}

func TestResourcesSetLimitsReportsFailedClear(t *testing.T) {
	for _, call := range []string{"config unset c1 limits.cpu", "config device unset c1 root size"} {
		runner := &resourcesFakeRunner{responses: map[string]resourcesFakeResponse{
			call: {out: "Error: permission denied", err: errors.New("exit status 1")},
		}}
		err := resources.NewManager(runner).SetLimits(context.Background(), "c1", "", "", "")
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Fatalf("%s: SetLimits = %v, want the LXD error", call, err)
		}
	}
}

func TestResourcesEnsureRestoresPortIsolation(t *testing.T) {
	responses := map[string]resourcesFakeResponse{
		"profile show " + resources.ProfileName: {out: "name: " + resources.ProfileName},
		"config show c1":                        {out: "profiles:\n- default\n- " + resources.ProfileName + "\n"},
	}
	resourcesConvergedProfile(responses)
	resourcesConvergedNIC(responses)
	responses[resourcesNICGet("security.port_isolation")] = resourcesFakeResponse{out: "false\n"}
	runner := &resourcesFakeRunner{responses: responses}

	if err := resources.NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	want := "profile device set " + resources.ProfileName + " eth0 security.port_isolation true"
	if got := runner.called("profile device set"); !slices.Equal(got, []string{want}) {
		t.Fatalf("a profile whose isolation was turned off must be repaired: got %v", got)
	}
	if got := runner.called("profile device add"); len(got) != 0 {
		t.Fatalf("an existing device must be repaired in place, not added again: %v", got)
	}
}

func TestResourcesEnsureReportsUnexpectedDeviceErrors(t *testing.T) {
	responses := map[string]resourcesFakeResponse{
		"profile show " + resources.ProfileName: {out: "name: " + resources.ProfileName},
		resourcesNICGet("network"):              {out: "Error: permission denied", err: errors.New("exit status 1")},
	}
	resourcesConvergedProfile(responses)
	runner := &resourcesFakeRunner{responses: responses}

	err := resources.NewManager(runner).Ensure(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("Ensure = %v, want the device error", err)
	}
	if got := runner.called("profile device add"); len(got) != 0 {
		t.Fatalf("only a missing device may be added: %v", got)
	}
}
