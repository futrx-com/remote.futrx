// Package compaction is the contract a harness CLI implements to take part in
// native handoffs: how it recognizes a full context window, how it reads or
// compacts a source session, and how it counts tokens. The run feature runs the
// handoffs themselves.
package compaction

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Config comes from a harness integration. A nil factory means receive-only.
type Config struct {
	IsContextLimit func(service.Event) bool
	NewCompactor   func(source service.RunRequest) Compactor
	Tokenizer      func(model string) TokenCounter

	// Rules are the harness's compaction rules; the zero Rules mean
	// DefaultRules.
	Rules Rules
	// MaxMessageBytes is the most one message to the CLI may hold, which a
	// handoff must fit; 0 is no limit.
	MaxMessageBytes int
	// ViewsImages reports whether model can view an image file that
	// handed-over history points to; nil means every model can. A handoff to
	// a model that cannot is given no image files, only a note of what was
	// left out.
	ViewsImages func(model string) bool

	// NativeHistoryImport supports injecting context into an isolated thread.
	NativeHistoryImport bool
	// ProbeIncoming compacts staged history on an isolated receiver and archives
	// the trial. A successful native export identifies the resumable thread.
	ProbeIncoming RunSession
}

// TokenCounter counts the tokens a model's tokenizer produces for a string.
type TokenCounter interface{ Count(string) (int, error) }

// Integration is implemented by harness providers that take part in native
// handoffs. ConfigFor reads their Config through it.
type Integration interface{ CompactionConfig() Config }

// Compactor is bound to one source session, account and checkpoint.
type Compactor interface {
	Read(context.Context, func(service.Event)) error
	Compact(context.Context, func(service.Event)) error
}

// RunSession runs one harness request, streaming its events to the callback,
// and returns when the run ends.
type RunSession func(context.Context, service.RunRequest, func(service.Event)) error

// session is the Compactor built by NativeSession. It reruns the source
// request through run with a native read or compact context operation.
type session struct {
	source service.RunRequest
	run    RunSession
}

// ConfigFor returns provider's compaction Config, or a Config without native
// compaction support when provider does not implement Integration. Its Rules
// are DefaultRules unless the provider set its own.
func ConfigFor(provider any) Config {
	var cfg Config
	if p, ok := provider.(Integration); ok {
		cfg = p.CompactionConfig()
	}
	cfg.Rules = cfg.Rules.OrDefault()
	return cfg
}

// NativeSession adapts harnesses with native read and compact run modes.
// Integrations with a different transport can supply their own child factory.
func NativeSession(run RunSession) func(service.RunRequest) Compactor {
	return func(source service.RunRequest) Compactor { return &session{source: source, run: run} }
}

// Read runs the source session with the read operation, which exports its
// native context without compacting it, and streams the events to emit.
func (c *session) Read(ctx context.Context, emit func(service.Event)) error {
	req := c.source
	req.ContextOperation = service.ReadContext
	return c.run(ctx, req, emit)
}

// Compact runs the source session with the compact operation, which compacts
// its native context and exports the result, and streams the events to emit.
func (c *session) Compact(ctx context.Context, emit func(service.Event)) error {
	req := c.source
	req.ContextOperation = service.CompactContext
	return c.run(ctx, req, emit)
}
