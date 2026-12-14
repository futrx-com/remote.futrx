// Package harnesstest gives tests outside the harness feature the harness CLIs
// compiled into Remote. A feature's tests may import neither the harness
// integrations nor the composition root, so they reach the compiled catalog
// through here.
package harnesstest

import (
	"testing"

	remoteapp "github.com/futrx-com/remote.futrx.com/internal/app"
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// Descriptors returns the descriptor of every harness CLI compiled into
// Remote, in the order the server lists them, failing t when the catalog does
// not build.
func Descriptors(t testing.TB) []harnessmodule.Descriptor {
	t.Helper()
	catalog, err := remoteapp.CompiledHarnesses(coreconfig.Host{})
	if err != nil {
		t.Fatal(err)
	}
	return catalog.Descriptors()
}
