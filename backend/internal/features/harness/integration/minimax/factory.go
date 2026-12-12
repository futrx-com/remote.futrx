package minimax

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// APIEndpoints are where MiniMax's adapter sends its API requests: the
// Token Plan endpoint that validates keys and reads plan usage, and the
// model list. NewFactory uses MiniMax's own endpoints;
// NewFactoryWithEndpoints lets a caller, such as a test, point the adapter
// at another server.
type APIEndpoints struct {
	// Client sends the requests. Nil uses a client that times out after
	// MiniMaxAPIValidationTimeout and does not follow redirects.
	Client *http.Client
	// TokenPlanURL is the Token Plan remains endpoint.
	TokenPlanURL string
	// ModelsURL is the model list endpoint.
	ModelsURL string
}

// NewFactory returns MiniMax's module factory: its Adapter, run through the
// adapter bridge.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	return NewFactoryWithEndpoints(APIEndpoints{})(host)
}

// NewFactoryWithEndpoints returns the builder of MiniMax's module, as
// NewFactory builds it, with its API requests sent to endpoints; MiniMax's
// own stand in for those it leaves unset.
func NewFactoryWithEndpoints(endpoints APIEndpoints) module.FactoryBuilder {
	return func(host service.HostEnvironment) (module.Factory, error) {
		return runner.NewFactory(Adapter{endpoints: endpoints}, host)
	}
}

var _ module.FactoryBuilder = NewFactory
