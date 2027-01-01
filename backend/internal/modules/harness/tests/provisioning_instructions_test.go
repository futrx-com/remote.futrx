package tests

import (
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// provisioningPublicHostnamePlaceholder is the placeholder that
// provisioning.InstructionsTemplate documents replacing with the hostname.
const provisioningPublicHostnamePlaceholder = "{{PUBLIC_HOSTNAME}}"

func TestProvisioningInstructionsTemplateUsesInstalledHostname(t *testing.T) {
	content := string(provisioning.InstructionsTemplate("Remote.Example.com."))

	for _, want := range []string{
		"https://remote.example.com",
		"https://remote.example.com/agent-references/futrx-apps.md",
		"https://remote.example.com/agent-references/secrets.md",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("rendered instructions do not contain %q", want)
		}
	}
	if strings.Contains(content, provisioningPublicHostnamePlaceholder) {
		t.Fatal("rendered instructions still contain the hostname placeholder")
	}
	if strings.Contains(content, "remote.futrx.com") {
		t.Fatal("rendered instructions contain the production hostname")
	}
}
