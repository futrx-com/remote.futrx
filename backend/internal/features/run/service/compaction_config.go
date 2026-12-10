package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// CompactionConfig comes from a harness integration. A nil factory means receive-only.
type CompactionConfig struct {
	IsContextLimit func(harness.Event) bool
	NewCompactor   func(source harness.RunRequest) Compactor
	Tokenizer      func(model string) TokenCounter

	// NativeHistoryImport supports injecting context into an isolated thread.
	NativeHistoryImport bool
	// ProbeIncoming compacts staged history on an isolated receiver and archives
	// the trial. A successful native export identifies the resumable thread.
	ProbeIncoming runSession
}

// TokenCounter counts a model's tokens in a text.
type TokenCounter interface{ Count(string) (int, error) }

// CompactionIntegration is a harness that can take part in native handoffs.
type CompactionIntegration interface{ CompactionConfig() CompactionConfig }

// Compactor is bound to one source session, account and checkpoint.
type Compactor interface {
	Read(context.Context, func(harness.Event)) error
	Compact(context.Context, func(harness.Event)) error
}

// runSession runs one native request and streams its events.
type runSession func(context.Context, harness.RunRequest, func(harness.Event)) error

// nativeSession is a Compactor that asks the harness's own run to read or
// compact the source session.
type nativeSession struct {
	source harness.RunRequest
	run    runSession
}

// NativeSession adapts harnesses with native read and compact run modes.
// Integrations with a different transport can supply their own child factory.
func NativeSession(run runSession) func(harness.RunRequest) Compactor {
	return func(source harness.RunRequest) Compactor { return &nativeSession{source: source, run: run} }
}

// configFor returns the provider's compaction config, or the zero config for
// a provider that does not take part in native handoffs.
func configFor(provider any) CompactionConfig {
	if p, ok := provider.(CompactionIntegration); ok {
		return p.CompactionConfig()
	}
	return CompactionConfig{}
}

// Read exports the source session's native context unchanged.
func (c *nativeSession) Read(ctx context.Context, emit func(harness.Event)) error {
	req := c.source
	req.ContextOperation = harness.ReadContext
	return c.run(ctx, req, emit)
}

// Compact compacts the source session and exports the result.
func (c *nativeSession) Compact(ctx context.Context, emit func(harness.Event)) error {
	req := c.source
	req.ContextOperation = harness.CompactContext
	return c.run(ctx, req, emit)
}
