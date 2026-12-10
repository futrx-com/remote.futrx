package codexharness

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// buildAppServerThreadRequest builds the request that opens the run's thread:
// thread/start for a new session, thread/fork when req.Fork is set (cut at
// NativeCheckpoint through lastTurnId), and thread/resume otherwise. It carries
// the approval, sandbox, cwd, model, service tier, and developer instructions,
// and defers goal continuation for context exports, checkpoint or history
// forks, and restored compacted sessions.
func buildAppServerThreadRequest(req service.RunRequest) appServerThreadRequest {
	approvalPolicy := service.NormalizeApprovalPolicy(req.Preferences.ApprovalPolicy)
	sandboxPolicy := service.NormalizeSandboxPolicy(req.Preferences.SandboxPolicy)
	request := appServerThreadRequest{
		Method: "thread/start",
		Params: appServerThreadParams{
			ApprovalPolicy: approvalPolicy,
			Sandbox:        legacySandboxMode(sandboxPolicy),
			ServiceName:    "remote-futrx",
		},
	}
	if req.ExportsContext() {
		if req.ContextOperation == service.CompactContext {
			request.Params.ModelProvider = compactModelProvider(req.Provider)
		}
		request.Params.DeferGoalContinuation = true
	}
	if cwd := strings.TrimSpace(req.Cwd); cwd != "" {
		request.Params.Cwd = cwd
	}
	if model := sanitizeModel(req.Model); model != "" {
		request.Params.Model = model
	}
	if tier := serviceTierArg(req.Preferences.ServiceTier); tier != "" {
		request.Params.ServiceTier = tier
	}
	// Sent on start, resume and fork alike. A resumed or forked thread may
	// still see its stored instructions on the first turn after a cold resume
	// (openai/codex#19045); new threads are not affected.
	request.Params.DeveloperInstructions = req.Instructions.Text()
	if req.ResumeID == "" {
		return request
	}
	request.Params.ServiceName = ""
	request.Params.ThreadID = req.ResumeID
	// Only the thread metadata is used here. Returning a long chat's turn
	// history can otherwise make the resume or fork response many MiB.
	request.Params.ExcludeTurns = true
	if req.Fork {
		request.Method = "thread/fork"
		if req.NativeCheckpoint != "" || req.HistoryPrefix != "" {
			request.Params.LastTurnID = req.NativeCheckpoint
			request.Params.DeferGoalContinuation = true
		}
		return request
	}
	request.Method = "thread/resume"
	request.Params.DeferGoalContinuation = req.RestoreCompactedSession
	return request
}

// buildAppServerTurnParams builds the turn/start params that send req.Prompt to
// threadID with model, in plan mode only for plan runs, with the requested
// reasoning effort, approval and sandbox policies, and service tier.
func buildAppServerTurnParams(req service.RunRequest, threadID, model string) appServerTurnParams {
	mode := service.RunModeDefault
	if req.Mode == service.RunModePlan {
		mode = service.RunModePlan
	}
	effort := reasoningEffortArg(req.Preferences.ReasoningEffort)
	var reasoningEffort *string
	if effort != "" {
		reasoningEffort = &effort
	}
	params := appServerTurnParams{
		ApprovalPolicy: service.NormalizeApprovalPolicy(req.Preferences.ApprovalPolicy),
		CollaborationMode: appServerCollaborationMode{
			Mode: mode,
			Settings: appServerCollaborationSettings{
				Model:           model,
				ReasoningEffort: reasoningEffort,
			},
		},
		Effort:        effort,
		Input:         []appServerUserInput{{Text: req.Prompt, Type: "text"}},
		Model:         model,
		SandboxPolicy: appServerSandboxPolicy{Type: service.NormalizeSandboxPolicy(req.Preferences.SandboxPolicy)},
		ThreadID:      threadID,
	}
	if tier := serviceTierArg(req.Preferences.ServiceTier); tier != "" {
		params.ServiceTier = tier
	}
	return params
}

// legacySandboxMode maps a sandbox policy to the kebab-case sandbox mode that
// thread requests take: "read-only", "danger-full-access", or, by default,
// "workspace-write".
func legacySandboxMode(policy string) string {
	switch service.NormalizeSandboxPolicy(policy) {
	case "readOnly":
		return "read-only"
	case "dangerFullAccess":
		return "danger-full-access"
	default:
		return "workspace-write"
	}
}

// sanitizeModel trims a model name and drops everything from the first "["
// (a variant suffix such as "[1m]").
func sanitizeModel(model string) string {
	model = strings.TrimSpace(model)
	if idx := strings.Index(model, "["); idx > 0 {
		model = strings.TrimSpace(model[:idx])
	}
	return model
}

// reasoningEffortArg returns the reasoning effort as an app-server value, or ""
// when it is unset or contains unsafe characters.
func reasoningEffortArg(effort service.ReasoningEffort) string {
	return service.NormalizeCapabilityValue(string(effort))
}

// serviceTierArg returns the service tier as an app-server value, or "" when it
// is unset or contains unsafe characters.
func serviceTierArg(tier service.ServiceTier) string {
	return service.NormalizeCapabilityValue(string(tier))
}
