package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/profiles"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestProfilesCatalogReturnsDefensiveSnapshots(t *testing.T) {
	configured := []harnessprovisioning.Profile{{
		ID: "agent",
		Credentials: harnessprovisioning.CredentialSpec{
			Files: []harnessprovisioning.CredentialFile{{HostPath: "original"}},
		},
	}}
	catalog := profiles.NewCatalog(configured)
	configured[0].Credentials.Files[0].HostPath = "mutated input"

	first := catalog.Snapshot()
	first[0].Credentials.Files[0].HostPath = "mutated snapshot"
	second := catalog.Snapshot()

	if got := second[0].Credentials.Files[0].HostPath; got != "original" {
		t.Fatalf("snapshot host path = %q, want original", got)
	}
}
