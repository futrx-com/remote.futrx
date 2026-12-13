package capability

import (
	"context"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// catalogFlights coalesces simultaneous discovery requests for the same
// execution environment. Completed results are deliberately removed from the
// flight map: Service retains them in catalogCache according to the backend's
// freshness policy, while this guard only prevents duplicate CLI processes
// when several requests overlap.
type catalogFlights struct {
	mu      sync.Mutex
	entries map[string]*catalogFlight
}

// catalogFlight is one discovery in progress. done is closed once result and
// err are set, releasing every caller waiting on it.
type catalogFlight struct {
	done   chan struct{}
	result []service.Capabilities
	err    error
}

// newCatalogFlights returns a flight group with no discoveries running.
func newCatalogFlights() *catalogFlights {
	return &catalogFlights{entries: make(map[string]*catalogFlight)}
}

// do runs discover for key, or joins the discovery already running under that
// key, and returns a copy of its result. It blocks until the flight finishes.
// discover runs without ctx's cancellation, so the caller that started it waits
// for it to finish, while a caller that joined returns ctx.Err() once ctx ends.
func (f *catalogFlights) do(
	ctx context.Context,
	key string,
	discover func(context.Context) ([]service.Capabilities, error),
) ([]service.Capabilities, error) {
	f.mu.Lock()
	if running, ok := f.entries[key]; ok {
		f.mu.Unlock()
		select {
		case <-running.done:
			return cloneCapabilities(running.result), running.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	running := &catalogFlight{done: make(chan struct{})}
	f.entries[key] = running
	f.mu.Unlock()

	// A browser navigating away should stop waiting, but it should not cancel
	// discovery for other callers that joined the same flight. Service applies
	// the configured global deadline to each provider probe.
	running.result, running.err = discover(context.WithoutCancel(ctx))

	f.mu.Lock()
	delete(f.entries, key)
	close(running.done)
	f.mu.Unlock()

	return cloneCapabilities(running.result), running.err
}

// cloneCapabilities returns a deep copy of input, so callers can change the
// catalogs they receive without affecting cached or shared flight results.
func cloneCapabilities(input []service.Capabilities) []service.Capabilities {
	output := make([]service.Capabilities, len(input))
	for index, caps := range input {
		output[index] = caps.Clone()
	}
	return output
}
