package agent

import "slices"

// Resolve uses the same catalog order as the UI. Never silently change a selected
// account or provider if it disappears. An empty model ID can mean Auto.
func Resolve(choices []Harness, choice Choice) (Choice, Harness, error) {
	if len(choices) == 0 {
		return choice, Harness{}, ErrEmpty
	}
	for _, h := range choices {
		if choice.Harness != "" && choice.Harness != h.ID {
			continue
		}
		if len(h.Accounts) == 0 {
			if choice.Harness != "" {
				return choice, h, ErrEmpty
			}
			continue
		}
		if !h.SystemPrompt || !h.ReplaceTools {
			if choice.Harness != "" {
				return choice, h, ErrTools
			}
			continue
		}
		choice.Harness = h.ID
		if choice.Account == "" {
			choice.Account = h.Accounts[0].ID
			if slices.ContainsFunc(h.Accounts, func(n Named) bool { return n.ID == "default" }) {
				choice.Account = "default"
			}
		}
		if !slices.ContainsFunc(h.Accounts, func(n Named) bool { return n.ID == choice.Account }) {
			return choice, h, ErrChoice
		}
		model := slices.IndexFunc(h.Models, func(m Model) bool { return m.ID == choice.Model })
		if model < 0 && choice.Model == "" && len(h.Models) > 0 {
			model = 0
			choice.Model = h.Models[0].ID
		}
		if model < 0 {
			if choice.Model != "" || choice.Effort != "" {
				return choice, h, ErrChoice
			}
		} else {
			m := h.Models[model]
			if choice.Effort == "" && slices.Contains(m.Efforts, m.UsualEffort) {
				choice.Effort = m.UsualEffort
			}
			if choice.Effort != "" && !slices.Contains(m.Efforts, choice.Effort) {
				return choice, h, ErrChoice
			}
		}
		return choice, h, nil
	}
	if choice.Harness != "" {
		return choice, Harness{}, ErrChoice
	}
	if !slices.ContainsFunc(choices, func(h Harness) bool { return len(h.Accounts) > 0 }) {
		return choice, Harness{}, ErrEmpty
	}
	return choice, Harness{}, ErrTools
}
