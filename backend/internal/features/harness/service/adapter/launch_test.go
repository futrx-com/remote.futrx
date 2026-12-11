package adapter

import (
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// TestLaunchSpecValidateAcceptsAdapterArguments checks a spec with flags, an
// extra variable, and an instruction file.
func TestLaunchSpecValidateAcceptsAdapterArguments(t *testing.T) {
	spec := LaunchSpec{
		Args: []string{"-p", "hello", "--output-format", "stream-json"},
		Env:  []string{"ACME_FULL_LINKS=1", "EMPTY="},
		Assets: []provisioning.RuntimeAsset{
			{Path: "/root/.acme/rules/remote.md", HashPath: "/root/.acme/rules/.remote.sha256", Content: []byte("Be brief.")},
		},
	}
	if err := spec.Validate(deviceCodeManifest(), Run{}); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

// TestLaunchSpecValidateChecksTempFiles checks that temporary files are
// unique plain names inside the run's folder.
func TestLaunchSpecValidateChecksTempFiles(t *testing.T) {
	ok := LaunchSpec{
		Args:      []string{"--append-system-prompt-file", "/tmp/run/instructions.md"},
		TempFiles: []TempFile{{Name: "instructions.md", Content: []byte("Be brief.")}},
	}
	if err := ok.Validate(deviceCodeManifest(), Run{}); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	for _, names := range [][]string{{"../escape.md"}, {"dir/file.md"}, {""}, {"a.md", "a.md"}} {
		spec := LaunchSpec{}
		for _, name := range names {
			spec.TempFiles = append(spec.TempFiles, TempFile{Name: name})
		}
		if err := spec.Validate(deviceCodeManifest(), Run{}); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("TempFiles %q: Validate() = %v, want ErrInvalidManifest", names, err)
		}
	}
}

// TestLaunchSpecValidateKeepsPlatformVariables checks that an adapter cannot
// set HOME, the home variable, or a stripped login variable.
func TestLaunchSpecValidateKeepsPlatformVariables(t *testing.T) {
	for _, entry := range []string{"HOME=/tmp", "ACME_HOME=/tmp/acme", "ACME_API_KEY=sk-1", "no-equals", "1BAD=x"} {
		err := LaunchSpec{Env: []string{entry}}.Validate(deviceCodeManifest(), Run{})
		if !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("Env %q: Validate() = %v, want ErrInvalidManifest", entry, err)
		}
	}
}

// TestLaunchSpecValidateRejectsOversizedArgument checks that a prompt too
// large for one exec argument is a transport limit, not a contract error.
func TestLaunchSpecValidateRejectsOversizedArgument(t *testing.T) {
	spec := LaunchSpec{Args: []string{"-p", strings.Repeat("x", maxArgumentBytes+1)}}
	if err := spec.Validate(deviceCodeManifest(), Run{}); !errors.Is(err, service.ErrPromptTransportLimit) {
		t.Fatalf("Validate() = %v, want ErrPromptTransportLimit", err)
	}
	spec = LaunchSpec{Args: []string{"a\x00b"}}
	if err := spec.Validate(deviceCodeManifest(), Run{}); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("Validate() with NUL = %v, want ErrInvalidManifest", err)
	}
}

// TestLaunchSpecValidateKeepsSecretVariables checks that an adapter cannot
// set the variables that secret options and MCP secrets arrive in.
func TestLaunchSpecValidateKeepsSecretVariables(t *testing.T) {
	manifest := deviceCodeManifest()
	manifest.Options = OptionSet{{ID: "acme.github_token", Label: "GitHub token", Type: OptionSecret, EnvVar: "GITHUB_TOKEN"}}
	run := Run{MCPServers: sampleMCPServers()}
	for _, entry := range []string{"GITHUB_TOKEN=x", "REMOTE_MCP_DOCS_AUTH=x"} {
		if err := (LaunchSpec{Env: []string{entry}}).Validate(manifest, run); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("Env %q: Validate() = %v, want ErrInvalidManifest", entry, err)
		}
	}
	if err := (LaunchSpec{Env: []string{"LOG_LEVEL=debug"}}).Validate(manifest, run); err != nil {
		t.Errorf("Validate() with an ordinary variable = %v", err)
	}
}
