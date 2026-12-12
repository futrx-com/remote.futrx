package resources

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

type fakeRunner struct {
	responses map[string]fakeResponse
	calls     []string
}

type fakeResponse struct {
	out string
	err error
}

func (f *fakeRunner) Available() bool { return true }

func (f *fakeRunner) Run(_ context.Context, args ...string) (string, error) {
	key := strings.Join(args, " ")
	f.calls = append(f.calls, key)
	r := f.responses[key]
	return r.out, r.err
}

func (f *fakeRunner) RunStdin(ctx context.Context, _ io.Reader, args ...string) (string, error) {
	return f.Run(ctx, args...)
}

func (f *fakeRunner) called(prefix string) []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// nicGet is the command that reads one setting of the profile's network device.
func nicGet(key string) string {
	return "profile device get " + ProfileName + " " + nicDevice + " " + key
}

// convergedNIC answers every network device read with the desired value.
func convergedNIC(responses map[string]fakeResponse) {
	for _, kv := range nicConfig {
		responses[nicGet(kv[0])] = fakeResponse{out: kv[1] + "\n"}
	}
}

func TestEnsureCreatesProfileAndAttaches(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{
		"profile show " + ProfileName: {err: errors.New("not found")},
		"config show c1":              {out: "profiles:\n- default\n"},
		nicGet("network"):             {out: "Error: Device doesn't exist", err: errors.New("exit status 1")},
	}}

	if err := NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	if got := runner.called("profile create"); len(got) != 1 {
		t.Fatalf("expected one profile create, got %v", got)
	}
	if got := runner.called("profile set"); len(got) != len(profileConfig) {
		t.Fatalf("expected %d profile set calls, got %v", len(profileConfig), got)
	}
	if got := runner.called("profile add c1"); len(got) != 1 {
		t.Fatalf("expected profile add, got %v", got)
	}
	want := "profile device add " + ProfileName + " eth0 nic network=lxdbr0 name=eth0 security.port_isolation=true"
	if got := runner.called("profile device add"); !slices.Equal(got, []string{want}) {
		t.Fatalf("the profile must add an isolated eth0 replacing the default profile's: got %v", got)
	}
}

func TestEnsureConvergedIsReadOnly(t *testing.T) {
	responses := map[string]fakeResponse{
		"profile show " + ProfileName: {out: "name: " + ProfileName},
		"config show c1":              {out: "profiles:\n- default\n- " + ProfileName + "\n"},
	}
	for _, kv := range profileConfig {
		responses["profile get "+ProfileName+" "+kv[0]] = fakeResponse{out: kv[1] + "\n"}
	}
	convergedNIC(responses)
	runner := &fakeRunner{responses: responses}

	if err := NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	for _, mutating := range []string{"profile create", "profile set", "profile add", "profile device add", "profile device set"} {
		if got := runner.called(mutating); len(got) != 0 {
			t.Fatalf("converged state must not mutate; got %v", got)
		}
	}
}

func TestEnsureRepairsDriftedKey(t *testing.T) {
	responses := map[string]fakeResponse{
		"profile show " + ProfileName: {out: "name: " + ProfileName},
		"config show c1":              {out: "profiles:\n- default\n- " + ProfileName + "\n"},
	}
	for _, kv := range profileConfig {
		responses["profile get "+ProfileName+" "+kv[0]] = fakeResponse{out: kv[1] + "\n"}
	}
	// One key drifted (hand-edited profile).
	responses["profile get "+ProfileName+" limits.memory"] = fakeResponse{out: "16GiB\n"}
	runner := &fakeRunner{responses: responses}

	if err := NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	got := runner.called("profile set")
	if len(got) != 1 || !strings.Contains(got[0], "limits.memory 4GiB") {
		t.Fatalf("expected exactly the drifted key to be reset, got %v", got)
	}
}

func TestSetLimitsAppliesContainerOverrides(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{}}

	if err := NewManager(runner).SetLimits(context.Background(), "c1", "4", "8GiB", "40GiB"); err != nil {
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

func TestSetLimitsClearsContainerOverrides(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{}}

	if err := NewManager(runner).SetLimits(context.Background(), "c1", "", "", ""); err != nil {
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

func TestEnsureRestoresPortIsolation(t *testing.T) {
	responses := map[string]fakeResponse{
		"profile show " + ProfileName: {out: "name: " + ProfileName},
		"config show c1":              {out: "profiles:\n- default\n- " + ProfileName + "\n"},
	}
	for _, kv := range profileConfig {
		responses["profile get "+ProfileName+" "+kv[0]] = fakeResponse{out: kv[1] + "\n"}
	}
	convergedNIC(responses)
	responses[nicGet("security.port_isolation")] = fakeResponse{out: "false\n"}
	runner := &fakeRunner{responses: responses}

	if err := NewManager(runner).Ensure(context.Background(), "c1"); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	want := "profile device set " + ProfileName + " eth0 security.port_isolation true"
	if got := runner.called("profile device set"); !slices.Equal(got, []string{want}) {
		t.Fatalf("a profile whose isolation was turned off must be repaired: got %v", got)
	}
	if got := runner.called("profile device add"); len(got) != 0 {
		t.Fatalf("an existing device must be repaired in place, not added again: %v", got)
	}
}

func TestEnsureReportsUnexpectedDeviceErrors(t *testing.T) {
	responses := map[string]fakeResponse{
		"profile show " + ProfileName: {out: "name: " + ProfileName},
		nicGet("network"):             {out: "Error: permission denied", err: errors.New("exit status 1")},
	}
	for _, kv := range profileConfig {
		responses["profile get "+ProfileName+" "+kv[0]] = fakeResponse{out: kv[1] + "\n"}
	}
	runner := &fakeRunner{responses: responses}

	err := NewManager(runner).Ensure(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("Ensure = %v, want the device error", err)
	}
	if got := runner.called("profile device add"); len(got) != 0 {
		t.Fatalf("only a missing device may be added: %v", got)
	}
}
