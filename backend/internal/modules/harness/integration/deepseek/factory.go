package deepseek

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// NewFactory registers DeepSeek Harness through the shared CLI runner.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	return runner.NewFactory(Adapter{}, host)
}
