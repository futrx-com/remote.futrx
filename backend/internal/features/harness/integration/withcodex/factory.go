package withcodex

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// NewFactory returns the builder of vendor's module, which must have a
// Responses API endpoint: Codex with its models, run through the adapter
// bridge.
func NewFactory(vendor vendors.Vendor) module.FactoryBuilder {
	return NewFactoryWithClient(vendor, nil)
}

// NewFactoryWithClient returns the builder of v's module, as
// NewFactory builds it, checking keys with client; nil uses a client that
// times out and does not follow redirects.
func NewFactoryWithClient(v vendors.Vendor, client *http.Client) module.FactoryBuilder {
	return func(host service.HostEnvironment) (module.Factory, error) {
		return runner.NewFactory(Adapter{vendor: vendor{v}, client: client}, host)
	}
}
