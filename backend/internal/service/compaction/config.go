// Package compaction coordinates native handoffs across harnesses.
package compaction

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Config comes from a harness integration. A nil factory means receive-only.
// Without a known tokenizer, the receiver makes the capacity decision.
type Config struct {
	// ImportHistory enables native history writes and compacting an imported
	// prefix in an isolated receiver thread. Only supporting adapters opt in.
	ImportHistory  func(context.Context, harness.RunRequest, func(harness.Event)) error
	IsContextLimit func(harness.Event) bool
	NewCompactor   func(source harness.RunRequest) Compactor
	Tokenizer      func(model string) TokenCounter
}

type TokenCounter interface{ Count(string) (int, error) }
type Integration interface{ CompactionConfig() Config }

func configFor(provider any) Config {
	if p, ok := provider.(Integration); ok {
		return p.CompactionConfig()
	}
	return Config{}
}

// Compactor is bound to one source session, account and checkpoint.
type Compactor interface {
	Read(context.Context, func(harness.Event)) error
	Compact(context.Context, func(harness.Event)) error
}

type runSession func(context.Context, harness.RunRequest, func(harness.Event)) error

// NativeSession adapts harnesses with native read and compact run modes.
// Integrations with a different transport can supply their own child factory.
func NativeSession(run runSession) func(harness.RunRequest) Compactor {
	return func(source harness.RunRequest) Compactor { return &session{source: source, run: run} }
}

type session struct {
	source harness.RunRequest
	run    runSession
}

func (c *session) Read(ctx context.Context, emit func(harness.Event)) error {
	req := c.source
	req.ContextOperation = harness.ReadContext
	return c.run(ctx, req, emit)
}
func (c *session) Compact(ctx context.Context, emit func(harness.Event)) error {
	req := c.source
	req.ContextOperation = harness.CompactContext
	return c.run(ctx, req, emit)
}
