package tests

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// adapterLoginEnvHarness is Antigravity with its login's variables and
// stripped variables replaced.
type adapterLoginEnvHarness struct {
	antigravity.Adapter
	env   []string
	strip []string
}

// Manifest returns Antigravity's manifest with the replaced variables.
func (h adapterLoginEnvHarness) Manifest() adapter.Manifest {
	manifest := h.Adapter.Manifest()
	manifest.Auth.Methods[0].Credentials.Env = h.env
	manifest.Auth.Methods[0].Credentials.StripEnv = h.strip
	return manifest
}

// TestAdapterCredentialsEnvRules checks the variables a login gives every
// command: NAME=value pairs that do not set a variable the method strips,
// and that a launch may not override.
func TestAdapterCredentialsEnvRules(t *testing.T) {
	for name, harness := range map[string]adapterLoginEnvHarness{
		"not an assignment": {env: []string{"FILE_LOGIN"}},
		"stripped":          {env: []string{"API_KEY=1"}, strip: []string{"API_KEY"}},
	} {
		if err := adapter.Validate(harness); !errors.Is(err, adapter.ErrInvalidManifest) {
			t.Errorf("Validate(%s) = %v, want ErrInvalidManifest", name, err)
		}
	}
	valid := adapterLoginEnvHarness{env: []string{"FILE_LOGIN=1"}, strip: []string{"API_KEY"}}
	if err := adapter.Validate(valid); err != nil {
		t.Fatalf("Validate(valid) = %v", err)
	}
	override := adapter.LaunchSpec{Env: []string{"FILE_LOGIN=0"}}
	if err := override.Validate(valid.Manifest(), adapter.Run{}); err == nil {
		t.Fatal("a launch overrode a login variable")
	}
}
