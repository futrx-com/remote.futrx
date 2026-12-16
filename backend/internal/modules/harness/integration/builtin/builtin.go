// Package builtin lists the harness CLIs compiled into Remote and builds
// their catalog. It is the one place that knows which CLIs exist and in what
// order; each CLI package owns its own factory. The service side never
// imports it: the commands that start Remote call NewCatalog.
package builtin

import (
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/deepseek"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/opencode"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/pi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withclaude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withcodex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// CLI is one harness CLI compiled into Remote: its package under
// integration/ and its factory.
type CLI struct {
	Package    string
	NewFactory module.FactoryBuilder
}

// CLIs returns the compiled-in CLIs in their reviewed registration order,
// which is the order the catalog, the agent picker, and host installs use:
// the harnesses of their own CLIs, then Claude Code and Codex with each
// other vendor's models.
func CLIs() []CLI {
	clis := []CLI{
		{Package: "claude", NewFactory: claude.NewFactory},
		{Package: "codex", NewFactory: codex.NewFactory},
		{Package: "kimi", NewFactory: kimi.NewFactory},
		{Package: "opencode", NewFactory: opencode.NewFactory},
		{Package: "deepseek", NewFactory: deepseek.NewFactory},
		{Package: "pi", NewFactory: pi.NewFactory},
		{Package: "antigravity", NewFactory: antigravity.NewFactory},
	}
	for _, vendor := range withclaude.Vendors() {
		clis = append(clis, CLI{Package: "withclaude", NewFactory: withclaude.NewFactory(vendor)})
	}
	for _, vendor := range withcodex.Vendors() {
		clis = append(clis, CLI{Package: "withcodex", NewFactory: withcodex.NewFactory(vendor)})
	}
	return clis
}

// NewCatalog returns the catalog of the compiled-in CLIs for the host
// environment core/config read at startup.
func NewCatalog(host coreconfig.Host) (*module.Catalog, error) {
	return NewCatalogFor(HostEnvironment(host))
}

// NewCatalogFor returns the catalog of the compiled-in CLIs for host.
func NewCatalogFor(host service.HostEnvironment) (*module.Catalog, error) {
	clis := CLIs()
	factories := make([]module.Factory, 0, len(clis))
	for _, cli := range clis {
		factory, err := cli.NewFactory(host)
		if err != nil {
			return nil, err
		}
		factories = append(factories, factory)
	}
	return module.NewCatalog(factories...)
}

// HostEnvironment returns what the harness CLIs need from the server's
// environment, as core/config read it at startup.
func HostEnvironment(host coreconfig.Host) service.HostEnvironment {
	environ := append([]string(nil), host.Environ...)
	return service.HostEnvironment{
		Home:            host.Home,
		ClaudeConfigDir: host.ClaudeConfigDir,
		CodexHome:       host.CodexHome,
		KimiCodeHome:    host.KimiCodeHome,
		Environ:         func() []string { return append([]string(nil), environ...) },
	}
}
