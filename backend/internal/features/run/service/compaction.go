package service

import (
	"context"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// Compaction coordinates native handoffs across harnesses: it opens one
// Handoff per user send, which reads the giver's native context, measures
// the receiver's window, and compacts or reduces history only when it does
// not fit.
type Compaction struct {
	deps CompactionDependencies
	// compacted keeps recent giver compactions for sends retried later.
	compacted *compactedExports
}

// CompactionDependencies are what Compaction reads. Only Providers is
// required: without Windows and Projects the receiver's window is
// unmeasured, without Accounts the giver's account is not rechecked,
// without Progress clients see no compaction status, and without Media
// images in history are only noted.
type CompactionDependencies struct {
	Providers HarnessRegistry
	Windows   ModelWindows
	Projects  ProjectReader
	Accounts  AccountAccess
	Progress  HandoffProgress
	// Media keeps the images a handoff takes out of history in the chat's
	// workspace, where the receiver opens them; without it they are only
	// noted.
	Media HandoffMedia
}

// HandoffMedia saves a file in a chat's uploads folder and returns the path
// the chat's agent opens it at. *workspacefilesservice.Service implements
// it.
type HandoffMedia interface {
	SaveChatFile(ctx context.Context, chatID, name string, data []byte) (string, error)
}

// ModelWindows reports a model's context window in tokens.
type ModelWindows interface {
	ContextWindow(context.Context, string, string, harnessservice.ProviderID, string) (int, error)
}

// ProjectReader reads a project, for the container its models run in.
type ProjectReader interface {
	Get(context.Context, project.ID) (project.Meta, error)
}

// HandoffProgress publishes a native compaction while it runs. The returned
// function ends it.
type HandoffProgress interface {
	BeginHandoffCompaction(chat.ID, chat.Provider, chat.Provider) func()
}

// HandoffUsage starts an accounting stream only for a native compaction that performs inference.
type HandoffUsage func(context.Context, chat.NativeSource) func(harnessservice.Event)

// NewCompaction returns a Compaction that uses deps.
func NewCompaction(deps CompactionDependencies) *Compaction {
	return &Compaction{deps: deps, compacted: &compactedExports{}}
}

// NewHandoff creates an independent operation for one user send. Retries reuse
// its source snapshot; concurrent chats never share a child or a capacity decision.
func (c *Compaction) NewHandoff(usage HandoffUsage) *Handoff {
	return &Handoff{compaction: c, usage: usage}
}

// newCompactor opens a read-only fork of the giver's session, or returns nil
// when the giver has no session or cannot export one.
func (c *Compaction) newCompactor(dst harnessservice.RunRequest, src chat.NativeSource) harnesscompaction.Compactor {
	if src.SessionID == "" {
		return nil
	}
	factory := harnesscompaction.ConfigFor(c.deps.Providers.Lookup(src.Provider)).NewCompactor
	if factory == nil {
		return nil
	}
	return factory(harnessservice.RunRequest{
		Provider: src.Provider, AccountID: src.AccountID, Model: src.Model, ProjectID: dst.ProjectID, Cwd: dst.Cwd, Instructions: dst.Instructions,
		ConversationID: dst.ConversationID, NativeConversationID: src.ConversationID, ResumeID: src.SessionID,
		NativeCheckpoint: src.Checkpoint, Fork: true,
		Preferences: harnessservice.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	})
}

// capacity measures the receiver's context window and how to count tokens
// for its model, either of which may be unknown, with its handoff rules and
// message limit.
func (c *Compaction) capacity(ctx context.Context, req harnessservice.RunRequest, cfg harnesscompaction.Config) receiverCapacity {
	capacity := receiverCapacity{rules: cfg.Rules.Handoff, maxBytes: cfg.MaxMessageBytes}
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
		p, err := c.deps.Projects.Get(ctx, project.ID(req.ProjectID))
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
