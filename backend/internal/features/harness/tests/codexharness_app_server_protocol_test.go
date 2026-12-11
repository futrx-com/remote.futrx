package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// codexharnessSentRequests runs req against an app server that opens thread
// "thread-123" for every thread request and returns the server, whose log
// holds what Remote sent it.
func codexharnessSentRequests(t *testing.T, req service.RunRequest) *codexharnessAppServer {
	t.Helper()
	server := codexharnessNewAppServer(t).thread("thread-123", "gpt-5.5")
	if _, err := server.run(t, req, "Codex", nil); err != nil {
		t.Fatal(err)
	}
	return server
}

// codexharnessSentTurn returns the turn/start params Remote sent for req.
func codexharnessSentTurn(t *testing.T, req service.RunRequest) codexharnessTurnParams {
	t.Helper()
	var params codexharnessTurnParams
	if err := json.Unmarshal(codexharnessSentRequests(t, req).params(t, "turn/start"), &params); err != nil {
		t.Fatal(err)
	}
	return params
}

// codexharnessSentThread returns the thread request Remote sent for req: its
// method and its raw and decoded params.
func codexharnessSentThread(t *testing.T, req service.RunRequest) (string, json.RawMessage, codexharnessThreadParams) {
	t.Helper()
	for _, message := range codexharnessSentRequests(t, req).requests(t) {
		switch message.Method {
		case "thread/start", "thread/resume", "thread/fork":
			var params codexharnessThreadParams
			if err := json.Unmarshal(message.Params, &params); err != nil {
				t.Fatal(err)
			}
			return message.Method, message.Params, params
		}
	}
	t.Fatal("no thread request was sent")
	return "", nil, codexharnessThreadParams{}
}

func TestCodexharnessAppServerTurnIncludesReasoningEffort(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{
		Preferences: service.RunPreferences{ReasoningEffort: "high"},
	})
	if params.Effort != "high" {
		t.Fatalf("effort = %q, want high", params.Effort)
	}
}

func TestCodexharnessAppServerTurnIgnoresInvalidReasoningEffort(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{
		Preferences: service.RunPreferences{ReasoningEffort: "extreme;invalid"},
	})

	if params.Effort != "" {
		t.Fatalf("invalid reasoning effort should not be sent: %#v", params)
	}
}

func TestCodexharnessAppServerTurnIncludesServiceTier(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{
		Preferences: service.RunPreferences{ServiceTier: "priority"},
	})
	if params.ServiceTier != "priority" {
		t.Fatalf("serviceTier = %q, want priority", params.ServiceTier)
	}
}

func TestCodexharnessAppServerTurnIncludesReasoningEffortAndServiceTier(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{
		Preferences: service.RunPreferences{
			ReasoningEffort: "xhigh",
			ServiceTier:     "default",
		},
	})
	if params.Effort != "xhigh" || params.ServiceTier != "default" {
		t.Fatalf("turn params = %#v", params)
	}
}

func TestCodexharnessAppServerTurnIgnoresInvalidServiceTier(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{
		Preferences: service.RunPreferences{ServiceTier: "turbo;invalid"},
	})

	if params.ServiceTier != "" {
		t.Fatalf("invalid service tier should not be sent: %#v", params)
	}
}

func TestCodexharnessAppServerTurnNormalizesExecutionPolicies(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{
		Preferences: service.RunPreferences{
			ApprovalPolicy: " never ",
			SandboxPolicy:  " readOnly ",
		},
	})
	if params.ApprovalPolicy != "never" || params.SandboxPolicy.Type != "readOnly" {
		t.Fatalf("turn execution policies = %#v", params)
	}

	params = codexharnessSentTurn(t, service.RunRequest{
		Preferences: service.RunPreferences{
			ApprovalPolicy: "unknown",
			SandboxPolicy:  "unknown",
		},
	})
	if params.ApprovalPolicy != "on-request" || params.SandboxPolicy.Type != "workspaceWrite" {
		t.Fatalf("turn execution policy fallbacks = %#v", params)
	}
}

func TestCodexharnessAppServerResumesThread(t *testing.T) {
	method, _, params := codexharnessSentThread(t, service.RunRequest{ResumeID: "thread-123"})
	if method != "thread/resume" || params.ThreadID != "thread-123" || !params.ExcludeTurns {
		t.Fatalf("thread request = %s %#v", method, params)
	}
}

func TestCodexharnessNativePlanTurnUsesCollaborationMode(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{Mode: service.RunModePlan})
	if params.CollaborationMode.Mode != service.RunModePlan {
		t.Fatalf("collaboration mode = %#v", params.CollaborationMode)
	}
	settings := params.CollaborationMode.Settings
	if settings.DeveloperInstructions != nil || settings.ReasoningEffort != nil {
		t.Fatalf("plan settings = %#v", settings)
	}
}

func TestCodexharnessNativePlanTurnUsesSelectedReasoningPreset(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{
		Mode: service.RunModePlan,
		Preferences: service.RunPreferences{
			ReasoningEffort: service.ReasoningEffort("high"),
		},
	})
	if params.CollaborationMode.Settings.ReasoningEffort == nil ||
		*params.CollaborationMode.Settings.ReasoningEffort != "high" {
		t.Fatalf("plan settings = %#v", params.CollaborationMode.Settings)
	}
}

func TestCodexharnessNativeDefaultTurnUsesProviderInstructions(t *testing.T) {
	params := codexharnessSentTurn(t, service.RunRequest{Mode: service.RunModeDefault})
	mode := params.CollaborationMode
	if mode.Mode != service.RunModeDefault {
		t.Fatalf("collaboration mode = %#v", mode)
	}
	settings := mode.Settings
	if settings.DeveloperInstructions != nil || settings.ReasoningEffort != nil {
		t.Fatalf("default settings = %#v", settings)
	}
}

func TestCodexharnessForkUsesNativeThreadFork(t *testing.T) {
	method, _, params := codexharnessSentThread(t, service.RunRequest{ResumeID: "thread-123", Fork: true})
	if method != "thread/fork" || params.ThreadID != "thread-123" || !params.ExcludeTurns {
		t.Fatalf("thread request = %s %#v", method, params)
	}
}

func TestCodexharnessThreadRequestsCarryDeveloperInstructions(t *testing.T) {
	rules := service.ProjectInstructions{Platform: "shared", Workspace: "project override"}
	for _, req := range []service.RunRequest{
		{Instructions: rules},
		{Instructions: rules, ResumeID: "thread-123"},
		{Instructions: rules, ResumeID: "thread-123", Fork: true},
	} {
		method, _, params := codexharnessSentThread(t, req)
		if params.DeveloperInstructions != rules.Text() {
			t.Fatalf("%s request = %#v, want developer instructions", method, params)
		}
	}
}

func TestCodexharnessThreadRequestOmitsEmptyDeveloperInstructions(t *testing.T) {
	_, encoded, _ := codexharnessSentThread(t, service.RunRequest{})
	if strings.Contains(string(encoded), "developerInstructions") {
		t.Fatalf("host thread request sent developer instructions: %s", encoded)
	}
}
