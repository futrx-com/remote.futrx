// Package rpc carries applications.Backend calls between Remote and the
// precompiled host program using hashicorp/go-plugin in net/rpc mode. The
// release builder and server must agree on this protocol. The application
// service uses the SDK types without importing the transport.
package rpc

import (
	"fmt"
	"net/rpc"
	"sync"

	goplugin "github.com/hashicorp/go-plugin"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// BackendName is the key both ends use to look the backend up in go-plugin's
// transport registry.
const BackendName = "backend"

// Handshake is the mutual check that stops a backend binary from being run as a
// normal program and stops the host from talking to an unrelated one. Its
// ProtocolVersion moves only when the wire shape below changes; the contract
// version a backend was compiled against is reported separately in its
// Descriptor.
var Handshake = goplugin.HandshakeConfig{
	ProtocolVersion:  4,
	MagicCookieKey:   "REMOTE_FUTRX_APPLICATION_BACKEND",
	MagicCookieValue: "b0f2b4b6-remote-futrx-application-backend",
}

// Serve runs a backend as a backend process. It is the whole of a backend's
// main():
//
//	func main() { rpc.Serve(&myBackend{}) }
//
// It blocks until the host closes the connection.
func Serve(backend applications.Backend) {
	serve(backend, nil)
}

// ServeWithRuntime constructs and serves a backend with capabilities owned by
// Remote. The runtime is usable only after the host binds it during startup;
// this happens before Backend.Init. Applications declare allowed events in
// application.json and may retain Runtime.Events wherever their business logic
// needs to emit them.
func ServeWithRuntime(build func(applications.Runtime) applications.Backend) {
	events := &runtimeEvents{}
	turns := &runtimeAgentTurns{}
	serveRuntime(build(applications.Runtime{Events: events, AgentTurns: turns}), events, turns)
}

func serve(backend applications.Backend, events *runtimeEvents) {
	serveRuntime(backend, events, nil)
}

func serveRuntime(backend applications.Backend, events *runtimeEvents, turns *runtimeAgentTurns) {
	goplugin.Serve(&goplugin.ServeConfig{
		HandshakeConfig: Handshake,
		Plugins: goplugin.PluginSet{
			BackendName: &Adapter{Impl: backend, events: events, turns: turns},
		},
	})
}

// runtimeEvents is the application-side handle returned before the host has
// connected. The transport binds its core-owned implementation exactly once
// during startup, before any Backend.Init or Handle call can use it.
type runtimeEvents struct {
	mu      sync.RWMutex
	emitter applications.EventEmitter
}

var _ applications.EventEmitter = (*runtimeEvents)(nil)

func (events *runtimeEvents) Emit(publication applications.Publication) error {
	events.mu.RLock()
	emitter := events.emitter
	events.mu.RUnlock()
	if emitter == nil {
		return fmt.Errorf("application event runtime is not initialized")
	}
	return emitter.Emit(publication)
}

func (events *runtimeEvents) bind(emitter applications.EventEmitter) error {
	if emitter == nil {
		return fmt.Errorf("application event emitter is nil")
	}
	events.mu.Lock()
	defer events.mu.Unlock()
	if events.emitter != nil {
		return fmt.Errorf("application event runtime is already initialized")
	}
	events.emitter = emitter
	return nil
}

// Adapter adapts applications.Backend to go-plugin. The host constructs it with a
// nil Impl (it only ever asks for a client); the backend process constructs it
// with its implementation.
type Adapter struct {
	Impl   applications.Backend
	events *runtimeEvents
	turns  *runtimeAgentTurns
}

var _ goplugin.Plugin = (*Adapter)(nil)

func (p *Adapter) Server(broker *goplugin.MuxBroker) (any, error) {
	return &server{impl: p.Impl, events: p.events, turns: p.turns, broker: broker}, nil
}

func (p *Adapter) Client(broker *goplugin.MuxBroker, client *rpc.Client) (any, error) {
	return &Client{client: client, broker: broker}, nil
}
