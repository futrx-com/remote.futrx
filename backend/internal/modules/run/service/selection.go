package service

import (
	"context"
	"maps"
	"slices"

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
		h := api.AgentHarness{Harness: string(p.Provider), Label: p.Label, Models: []api.AgentModel{}}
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
	if in.Selection == (api.AgentSelection{}) {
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
