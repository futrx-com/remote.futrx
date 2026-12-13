package codex

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// NewFactory returns Codex's module factory: its Adapter, run through the
// adapter bridge. A host login that is an API key is refused before it is
// copied into a project container.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	return runner.NewFactory(Adapter{}, host, module.WithProjectPreparation(module.ProjectPreparationPolicy{
		CLIErrorOperation: "codex CLI unavailable in container",
		BeforeCredentials: refuseAPIKeyLogin,
	}))
}
