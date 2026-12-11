package service

import (
	"context"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Compaction coordinates native handoffs across harnesses: it opens one
// Handoff per user send, which reads the giver's native context, measures
// the receiver's window, and compacts or reduces history only when it does
// not fit.
type Compaction struct{ deps CompactionDependencies }

// CompactionDependencies are what Compaction reads. Only Providers is
// required: without Windows and Projects the receiver's window is
// unmeasured, without Accounts the giver's account is not rechecked, and
// without Progress clients see no compaction status.
type CompactionDependencies struct {
	Providers HarnessRegistry
	Windows   ModelWindows
	Projects  ProjectReader
	Accounts  AccountAccess
	Progress  HandoffProgress
}

// ModelWindows reports a model's context window in tokens.
type ModelWindows interface {
	ContextWindow(context.Context, string, string, harness.ProviderID, string) (int, error)
}

// ProjectReader reads a project, for the container its models run in.
type ProjectReader interface {
	Get(context.Context, projectservice.ID) (projectservice.Meta, error)
}

// HandoffProgress publishes a native compaction while it runs. The returned
// function ends it.
type HandoffProgress interface {
	BeginHandoffCompaction(chatservice.ID, chatservice.Provider, chatservice.Provider) func()
}

// HandoffUsage starts an accounting stream only for a native compaction that performs inference.
type HandoffUsage func(context.Context, chatservice.NativeSource) func(harness.Event)

// NewCompaction returns a Compaction that uses deps.
func NewCompaction(deps CompactionDependencies) *Compaction { return &Compaction{deps: deps} }

// NewHandoff creates an independent operation for one user send. Retries reuse
// its source snapshot; concurrent chats never share a child or a capacity decision.
func (c *Compaction) NewHandoff(usage HandoffUsage) *Handoff {
	return &Handoff{compaction: c, usage: usage}
}

// newCompactor opens a read-only fork of the giver's session, or returns nil
// when the giver has no session or cannot export one.
func (c *Compaction) newCompactor(dst harness.RunRequest, src chatservice.NativeSource) Compactor {
	if src.SessionID == "" {
		return nil
	}
	factory := configFor(c.deps.Providers.Lookup(src.Provider)).NewCompactor
	if factory == nil {
		return nil
	}
	return factory(harness.RunRequest{
		Provider: src.Provider, AccountID: src.AccountID, Model: src.Model, ProjectID: dst.ProjectID, Cwd: dst.Cwd, Instructions: dst.Instructions,
		ConversationID: dst.ConversationID, NativeConversationID: src.ConversationID, ResumeID: src.SessionID,
		NativeCheckpoint: src.Checkpoint, Fork: true,
		Preferences: harness.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	})
}

// capacity measures the receiver's context window and how to count tokens
// for its model. Either may be unknown.
func (c *Compaction) capacity(ctx context.Context, req harness.RunRequest, cfg CompactionConfig) receiverCapacity {
	var capacity receiverCapacity
	if cfg.Tokenizer != nil {
		capacity.codec = cfg.Tokenizer(req.Model)
	}
	if c.deps.Windows == nil {
		return capacity
	}
	var container string
	if req.ProjectID != "" {
		if c.deps.Projects == nil {
			return capacity
		}
		p, err := c.deps.Projects.Get(ctx, projectservice.ID(req.ProjectID))
		if err != nil {
			return capacity
		}
		container = p.ContainerName
	}
	window, err := c.deps.Windows.ContextWindow(ctx, req.ProjectID, container, req.Provider, req.Model)
	if err == nil && window > 0 {
		capacity.window = int64(window)
	}
	return capacity
}
