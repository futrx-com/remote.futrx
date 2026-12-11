package antigravity

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// NewFactory returns Antigravity's module factory: its Adapter, run through
// the adapter bridge.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	return runner.NewFactory(Adapter{}, host)
}
