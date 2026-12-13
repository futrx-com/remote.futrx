package tests

import (
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// TestAdapterLaunchSpecValidateAcceptsAdapterArguments checks a spec with flags, an
// extra variable, and an instruction file.
func TestAdapterLaunchSpecValidateAcceptsAdapterArguments(t *testing.T) {
	spec := adapter.LaunchSpec{
		Args: []string{"-p", "hello", "--output-format", "stream-json"},
		Env:  []string{"ACME_FULL_LINKS=1", "EMPTY="},
		Assets: []provisioning.RuntimeAsset{
			{Path: "/root/.acme/rules/remote.md", HashPath: "/root/.acme/rules/.remote.sha256", Content: []byte("Be brief.")},
		},
	}
	if err := spec.Validate(adapterDeviceCodeManifest(), adapter.Run{}); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

// TestAdapterLaunchSpecValidateChecksTempFiles checks that temporary files are
// unique plain names inside the run's folder.
func TestAdapterLaunchSpecValidateChecksTempFiles(t *testing.T) {
	ok := adapter.LaunchSpec{
		Args:      []string{"--append-system-prompt-file", "/tmp/run/instructions.md"},
		TempFiles: []adapter.TempFile{{Name: "instructions.md", Content: []byte("Be brief.")}},
	}
	if err := ok.Validate(adapterDeviceCodeManifest(), adapter.Run{}); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	for _, names := range [][]string{{"../escape.md"}, {"dir/file.md"}, {""}, {"a.md", "a.md"}} {
		spec := adapter.LaunchSpec{}
		for _, name := range names {
			spec.TempFiles = append(spec.TempFiles, adapter.TempFile{Name: name})
		}
		if err := spec.Validate(adapterDeviceCodeManifest(), adapter.Run{}); !errors.Is(err, adapter.ErrInvalidManifest) {
			t.Errorf("TempFiles %q: Validate() = %v, want ErrInvalidManifest", names, err)
		}
	}
}

// TestAdapterLaunchSpecValidateKeepsPlatformVariables checks that an adapter cannot
// set HOME, the home variable, or a stripped login variable.
func TestAdapterLaunchSpecValidateKeepsPlatformVariables(t *testing.T) {
	for _, entry := range []string{"HOME=/tmp", "ACME_HOME=/tmp/acme", "ACME_API_KEY=sk-1", "no-equals", "1BAD=x"} {
		err := adapter.LaunchSpec{Env: []string{entry}}.Validate(adapterDeviceCodeManifest(), adapter.Run{})
		if !errors.Is(err, adapter.ErrInvalidManifest) {
			t.Errorf("Env %q: Validate() = %v, want ErrInvalidManifest", entry, err)
		}
	}
}

// adapterMaxArgumentBytes is the largest single exec argument LaunchSpec.Validate
// accepts: Linux's MAX_ARG_STRLEN, 128 KiB, less its terminating NUL.
const adapterMaxArgumentBytes = 128<<10 - 1

// TestAdapterLaunchSpecValidateRejectsOversizedArgument checks that a prompt too
// large for one exec argument is a transport limit, not a contract error.
func TestAdapterLaunchSpecValidateRejectsOversizedArgument(t *testing.T) {
	spec := adapter.LaunchSpec{Args: []string{"-p", strings.Repeat("x", adapterMaxArgumentBytes+1)}}
	if err := spec.Validate(adapterDeviceCodeManifest(), adapter.Run{}); !errors.Is(err, service.ErrPromptTransportLimit) {
		t.Fatalf("Validate() = %v, want ErrPromptTransportLimit", err)
	}
	// The limit itself still fits, which pins the value copied above.
	spec = adapter.LaunchSpec{Args: []string{"-p", strings.Repeat("x", adapterMaxArgumentBytes)}}
	if err := spec.Validate(adapterDeviceCodeManifest(), adapter.Run{}); err != nil {
		t.Fatalf("Validate() at the limit = %v, want nil", err)
	}
	spec = adapter.LaunchSpec{Args: []string{"a\x00b"}}
	if err := spec.Validate(adapterDeviceCodeManifest(), adapter.Run{}); !errors.Is(err, adapter.ErrInvalidManifest) {
		t.Fatalf("Validate() with NUL = %v, want ErrInvalidManifest", err)
	}
}

// TestAdapterLaunchSpecValidateKeepsSecretVariables checks that an adapter cannot
// set the variables that secret options and MCP secrets arrive in.
func TestAdapterLaunchSpecValidateKeepsSecretVariables(t *testing.T) {
	manifest := adapterDeviceCodeManifest()
	manifest.Options = adapter.OptionSet{{ID: "acme.github_token", Label: "GitHub token", Type: adapter.OptionSecret, EnvVar: "GITHUB_TOKEN"}}
	run := adapter.Run{MCPServers: adapterSampleMCPServers()}
	for _, entry := range []string{"GITHUB_TOKEN=x", "REMOTE_MCP_DOCS_AUTH=x"} {
		if err := (adapter.LaunchSpec{Env: []string{entry}}).Validate(manifest, run); !errors.Is(err, adapter.ErrInvalidManifest) {
			t.Errorf("Env %q: Validate() = %v, want ErrInvalidManifest", entry, err)
		}
	}
	if err := (adapter.LaunchSpec{Env: []string{"LOG_LEVEL=debug"}}).Validate(manifest, run); err != nil {
		t.Errorf("Validate() with an ordinary variable = %v", err)
	}
}
