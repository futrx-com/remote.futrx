package service

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// CLIModels reads capabilities for an already authorized chat.
type CLIModels interface {
	ListAuthorized(context.Context, string) ([]harnessservice.Capabilities, error)
}

// CLIAccounts lists usable login labels by ID.
type CLIAccounts interface {
	Usable(context.Context, harnessservice.ProviderID) map[string]string
}

var toolName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]{0,63}$`)

// WithCLICatalog enables discovery and per-turn selection.
func WithCLICatalog(models CLIModels, accounts CLIAccounts) Option {
	return func(s *Service) { s.models = models; s.accounts = accounts }
}

// listChoices returns safe metadata for the authorized chat's execution scope.
func listChoices(s *Service, ctx context.Context, m chat.Meta, a Actor) ([]api.AgentHarness, error) {
	if s.models == nil || s.accounts == nil {
		return nil, run.ErrCLISelection
	}
	ctx = accountActorContext(ctx, StartInput{Actor: a})
	caps, err := s.models.ListAuthorized(ctx, string(m.ProjectID))
	if err != nil {
		return nil, err
	}
	out := []api.AgentHarness{}
	for _, p := range caps {
		accounts := s.accounts.Usable(ctx, p.Provider)
		if len(accounts) == 0 {
			continue
		}
		h := api.AgentHarness{Stream: true, Harness: string(p.Provider), Label: p.Label, Models: []api.AgentModel{}}
		if s.harnessPolicy != nil {
			if d, ok := s.harnessPolicy.Descriptor(h.Harness); ok {
				h.SystemPrompt, h.ReplaceTools = d.Features.AppOverrides, d.Features.AppOverrides
				h.CustomTools = d.Features.CustomTools
			}
		}
		for _, key := range slices.Sorted(maps.Keys(accounts)) {
			h.Accounts = append(h.Accounts, api.AgentAccount{ID: key, Label: accounts[key]})
		}
		for _, model := range p.Models {
			if model.Hidden {
				continue
			}
			item := api.AgentModel{ID: model.ID, Label: model.Label, DefaultReasoningEffort: model.DefaultReasoningEffort, ReasoningEfforts: []string{}}
			for _, e := range model.ReasoningEfforts {
				if e.Value != "" {
					item.ReasoningEfforts = append(item.ReasoningEfforts, e.Value)
				}
			}
			h.Models = append(h.Models, item)
		}
		if p.Default {
			out = slices.Insert(out, 0, h)
		} else {
			out = append(out, h)
		}
	}
	return out, nil
}

// selectCLI validates the effective choices before admission. Switching
// harnesses resets provider-specific defaults. The stored chat is untouched.
func selectCLI(s *Service, ctx context.Context, in *StartInput) error {
	if in.Selection == (api.AgentSelection{}) && in.Overrides == nil {
		return nil
	}
	m, err := s.store.Get(ctx, in.ChatID)
	if err != nil {
		return err
	}
	if m.SetupRepair {
		return run.ErrCLISelection
	}
	if in.cliScope == nil {
		scope := scopeFor(m)
		in.cliScope = &scope
	}
	catalog, err := listChoices(s, ctx, m, in.Actor)
	if err != nil {
		return err
	}
	in.applyCLI(&m)
	if in.Overrides != nil {
		if m.PrivateOwner == "" || m.PrivateOwner != in.Actor.Email || m.ApplicationInstanceID != in.ApplicationInstanceID || (!in.fromWorkspace && in.ApplicationInstanceID == "") {
			return run.ErrCLIGrant
		}
		if err := validateOverrides(catalog, string(m.Provider), in.Overrides, in.Stream); err != nil {
			return err
		}
	}
	return validateSelection(catalog, m)
}

// validateSelection checks a new chat or an existing chat with overrides.
func validateSelection(catalog []api.AgentHarness, m chat.Meta) error {
	for _, h := range catalog {
		if h.Harness != string(m.Provider) {
			continue
		}
		account := m.AccountID
		if account == "" {
			account = "default"
		}
		if !slices.ContainsFunc(h.Accounts, func(a api.AgentAccount) bool { return a.ID == account }) {
			return run.ErrCLISelection
		}
		if m.Model == "" && m.ReasoningEffort == "" {
			return nil
		}
		for _, model := range h.Models {
			if model.ID == m.Model && (m.ReasoningEffort == "" || slices.Contains(model.ReasoningEfforts, m.ReasoningEffort)) {
				return nil
			}
		}
	}
	return run.ErrCLISelection
}

// validateOverrides rejects unsupported tools before any provider is invoked.
// Functions are data only. Remote never executes an app-provided command.
func validateOverrides(catalog []api.AgentHarness, provider string, o *api.AgentOverrides, stream bool) error {
	if !slices.ContainsFunc(catalog, func(h api.AgentHarness) bool {
		return h.Harness == provider && h.ReplaceTools && (o.SystemPrompt == "" || h.SystemPrompt) && (len(o.Tools) == 0 || h.CustomTools)
	}) {
		return run.ErrCLIOverrides
	}
	if len(o.Tools) > 0 && !stream {
		return run.ErrCLIStreamRequired
	}
	if len(o.Tools) > 32 || len(o.SystemPrompt) > 32<<10 || strings.ContainsRune(o.SystemPrompt, 0) || (o.SystemPrompt != "" && strings.TrimSpace(o.SystemPrompt) == "") {
		return run.ErrCLIOverrides
	}
	names := map[string]bool{}
	total := 0
	for _, tool := range o.Tools {
		var schema struct{ Type string }
		total += len(tool.Parameters) + len(tool.Description)
		if !toolName.MatchString(tool.Name) || names[tool.Name] || strings.TrimSpace(tool.Description) == "" || total > 64<<10 || json.Unmarshal(tool.Parameters, &schema) != nil || schema.Type != "object" {
			return run.ErrCLIOverrides
		}
		names[tool.Name] = true
	}
	return nil
}
