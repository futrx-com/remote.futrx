// Package app wires the features: it builds each feature and connects them.
package app

import (
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// NewHarnessModules returns the catalog of the harness CLIs compiled into
// Remote, in their reviewed registration order, for the host core/config read.
// Each CLI package owns its factory; this list owns only which CLIs exist and
// in what order.
func NewHarnessModules(options coreconfig.Host) (*harnessmodule.Catalog, error) {
	host := HarnessHost(options)
	builders := []harnessmodule.FactoryBuilder{
		claude.NewFactory,
		codex.NewFactory,
		minimax.NewFactory,
		kimi.NewFactory,
		antigravity.NewFactory,
	}
	factories := make([]harnessmodule.Factory, 0, len(builders))
	for _, build := range builders {
		factory, err := build(host)
		if err != nil {
			return nil, err
		}
		factories = append(factories, factory)
	}
	return harnessmodule.NewCatalog(factories...)
}

// HarnessHost returns what the harness CLIs need from the server's
// environment, as core/config read it at startup.
func HarnessHost(options coreconfig.Host) harnessservice.HostEnvironment {
	environ := append([]string(nil), options.Environ...)
	return harnessservice.HostEnvironment{
		Home:            options.Home,
		ClaudeConfigDir: options.ClaudeConfigDir,
		CodexHome:       options.CodexHome,
		KimiCodeHome:    options.KimiCodeHome,
		Environ:         func() []string { return append([]string(nil), environ...) },
	}
}
