// Package harnesstest gives tests outside the harness module the harness CLIs
// compiled into Remote. A module's tests may import neither the harness
// integrations nor the composition root, so they reach the compiled catalog
// through here.
package harnesstest

import (
	"testing"

	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	harnessbuiltin "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/builtin"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// Descriptors returns the descriptor of every harness CLI compiled into
// Remote, in the order the server lists them, failing t when the catalog does
// not build.
func Descriptors(t testing.TB) []harnessmodule.Descriptor {
	t.Helper()
	catalog, err := harnessbuiltin.NewCatalog(coreconfig.Host{})
	if err != nil {
		t.Fatal(err)
	}
	return catalog.Descriptors()
}
