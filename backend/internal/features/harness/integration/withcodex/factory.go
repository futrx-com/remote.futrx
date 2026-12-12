package withcodex

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// NewFactory returns the builder of vendor's module: Codex with its
// models, run through the adapter bridge.
func NewFactory(vendor Vendor) module.FactoryBuilder {
	return NewFactoryWithClient(vendor, nil)
}

// NewFactoryWithClient returns the builder of vendor's module, as
// NewFactory builds it, checking keys with client; nil uses a client that
// times out and does not follow redirects.
func NewFactoryWithClient(vendor Vendor, client *http.Client) module.FactoryBuilder {
	return func(host service.HostEnvironment) (module.Factory, error) {
		return runner.NewFactory(Adapter{vendor: vendor, client: client}, host)
	}
}
