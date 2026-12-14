package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/image"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// imageInstallPreamble is the provider-neutral start of every install script,
// before the Node major version is filled in.
const imageInstallPreamble = `set -e
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq

# Core build / shell / network deps, plus git + ssh + jq for everyday agent
# work. python3-pip pulls in python3 too. Skip wrangler/aws/gcloud/hcloud —
# project-specific; agent installs them on demand and records in
# /workspace/setup.sh (replayed automatically after each reprovision).
apt-get install -y -qq \
    curl ca-certificates gnupg \
    git openssh-client \
    jq build-essential python3-pip

# Node __NODE_MAJOR__ (provides node + npm + npx for agent CLIs and JS tooling).
NODE_MAJOR=__NODE_MAJOR__
curl -fsSL "https://deb.nodesource.com/setup_${NODE_MAJOR}.x" | bash - >/dev/null 2>&1
apt-get install -y -qq nodejs

# Official GitHub CLI repo. Auth comes from $GITHUB_TOKEN at runtime,
# pushed per-project from the Secrets UI.
curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg \
    | dd of=/usr/share/keyrings/githubcli-archive-keyring.gpg 2>/dev/null
chmod go+r /usr/share/keyrings/githubcli-archive-keyring.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" \
    > /etc/apt/sources.list.d/github-cli.list
apt-get update -qq
apt-get install -y -qq gh`

// imagePublishedDescription builds an image from profiles against a recording
// runtime and returns the description it was published with.
func imagePublishedDescription(t *testing.T, profiles []harnessprovisioning.Profile) string {
	t.Helper()
	runtime := &imageRecordingRuntime{available: true}
	builder := imageBuilder(runtime, &imageRecordingProfileSource{profiles: profiles}, image.Timing{})
	if err := builder.Build(context.Background(), "described"); err != nil {
		t.Fatalf("Build: %v", err)
	}
	prefix := "publish " + imageBuilderName + " described "
	for _, event := range runtime.events {
		if description, ok := strings.CutPrefix(event, prefix); ok {
			return description
		}
	}
	t.Fatalf("image was not published: %q", runtime.events)
	return ""
}

func TestImageRecipeUsesConfiguredProfiles(t *testing.T) {
	profiles := []harnessprovisioning.Profile{
		{ID: "alpha", CLI: harnessprovisioning.CLISpec{ImageLabel: "alpha-cli", Binary: "alpha", VersionArgs: []string{"--version"}, PackageName: "@example/alpha", Version: "1.2.3"}},
		{ID: "beta", CLI: harnessprovisioning.CLISpec{ImageLabel: "beta-cli", Binary: "beta", VersionArgs: []string{"version", "--short"}, PackageName: "@example/beta", Version: "4.5.6"}},
	}
	script, err := image.InstallScript(profiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"@example/alpha@1.2.3", "@example/beta@4.5.6", "which alpha beta", "alpha --version", "beta version --short"} {
		if !strings.Contains(script, want) {
			t.Fatalf("base image install script is missing %q", want)
		}
	}
	if got, want := imagePublishedDescription(t, profiles), "futrx remote dev base: ubuntu 24.04 + node "+harnessprovisioning.MustPin("NODE_MAJOR")+" + alpha-cli + beta-cli"; got != want {
		t.Fatalf("description = %q, want %q", got, want)
	}
}

func TestImageInstallScriptRejectsMissingProfilesAndIncompleteCLI(t *testing.T) {
	tests := []struct {
		name     string
		profiles []harnessprovisioning.Profile
		wantErr  string
	}{
		{name: "no profiles", wantErr: "no agent profiles configured"},
		{
			name: "missing npm package",
			profiles: []harnessprovisioning.Profile{{
				ID:  "alpha",
				CLI: harnessprovisioning.CLISpec{Binary: "alpha"},
			}},
			wantErr: `agent profile "alpha" has an incomplete CLI definition`,
		},
		{
			name: "missing install script",
			profiles: []harnessprovisioning.Profile{{
				ID: "script-agent",
				CLI: harnessprovisioning.CLISpec{
					Binary:      "script-agent",
					InstallMode: harnessprovisioning.InstallWithScript,
				},
			}},
			wantErr: `agent profile "script-agent" uses script install but has no install script`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			script, err := image.InstallScript(test.profiles)
			if script != "" {
				t.Fatalf("InstallScript() script = %q, want empty script on error", script)
			}
			if err == nil || err.Error() != test.wantErr {
				t.Fatalf("InstallScript() error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

func TestImageInstallScriptQuotesProviderOwnedShellArguments(t *testing.T) {
	profiles := []harnessprovisioning.Profile{{
		ID: "future-agent",
		CLI: harnessprovisioning.CLISpec{
			Name:        "Future Agent",
			Binary:      "future agent",
			VersionArgs: []string{"version; true", "--format=short"},
			PackageName: "@example/future agent",
			Version:     "1.2.3",
		},
	}}
	script, err := image.InstallScript(profiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"npm install -g '@example/future agent@1.2.3'",
		"which 'future agent' git",
		"'future agent' 'version; true' --format=short",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("base image install script is missing quoted argument %q:\n%s", want, script)
		}
	}
}

func TestImageInstallScriptDeduplicatesSharedHarnessCLI(t *testing.T) {
	sharedCLI := harnessprovisioning.CLISpec{
		ImageLabel:  "codex",
		Binary:      "codex",
		VersionArgs: []string{"--version"},
		PackageName: "@openai/codex",
		Version:     "1.2.3",
	}
	script, err := image.InstallScript([]harnessprovisioning.Profile{
		{ID: "codex", CLI: sharedCLI},
		{ID: "minimax", CLI: sharedCLI},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, sharedEntry := range []string{"@openai/codex@1.2.3", "codex --version"} {
		if count := strings.Count(script, sharedEntry); count != 1 {
			t.Fatalf("%q appears %d times in script:\n%s", sharedEntry, count, script)
		}
	}
	if !strings.Contains(script, "which codex git") {
		t.Fatalf("shared binary sanity check was not deduplicated:\n%s", script)
	}
}

func TestImageInstallScriptPreservesPlanOrderAndExactShellRendering(t *testing.T) {
	alphaCLI := harnessprovisioning.CLISpec{
		Binary:      "alpha cli",
		VersionArgs: []string{"version; true", "--format=short"},
		PackageName: "@example/alpha cli",
		Version:     "1.2.3",
	}
	profiles := []harnessprovisioning.Profile{
		{ID: "alpha", CLI: alphaCLI},
		{ID: "beta", CLI: harnessprovisioning.CLISpec{
			Binary:        "beta",
			VersionArgs:   []string{"--version"},
			InstallMode:   harnessprovisioning.InstallWithScript,
			InstallScript: "curl -fsSL https://example.test/beta | bash\ninstall beta",
		}},
		{ID: "alpha-alias", CLI: alphaCLI},
		{ID: "gamma", CLI: harnessprovisioning.CLISpec{
			Binary:      "alpha cli",
			VersionArgs: []string{"version"},
			PackageName: "@example/gamma",
		}},
	}

	script, err := image.InstallScript(profiles)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(imageInstallPreamble, "__NODE_MAJOR__", harnessprovisioning.MustPin("NODE_MAJOR")) +
		"\n\n# Agent CLIs.\nnpm install -g '@example/alpha cli@1.2.3' @example/gamma --silent 2>&1 | tail -8" +
		"\n\n# Script-installed agent CLI.\n(\ncurl -fsSL https://example.test/beta | bash\ninstall beta\n)" +
		"\n\n# Sanity check the full toolchain.\nwhich 'alpha cli' beta git gh jq node npm python3 ssh\n" +
		"'alpha cli' 'version; true' --format=short\n" +
		"beta --version\n" +
		"'alpha cli' version\n" +
		"node --version\ngh --version | head -1"
	if script != want {
		t.Fatalf("InstallScript() =\n%s\n\nwant:\n%s", script, want)
	}
}
