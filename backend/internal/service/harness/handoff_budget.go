package harness

// HandoffBudgetBytes is a conservative input policy, not a tokenizer. Charge
// one token per UTF-8 byte and reserve a quarter of the advertised window for
// native instructions, tools and output. Unknown models get a small explicit
// transfer allowance without advertising an invented model context window.
func HandoffBudgetBytes(provider ProviderID, contextWindow int) int {
	budget := 16 * 1024
	if contextWindow > 0 {
		budget = contextWindow/4*3 + contextWindow%4*3/4
	}
	if provider == ProviderKimi {
		budget = min(budget, KimiPromptArgumentBytes)
	}
	return budget
}

// Kimi transports its entire prompt in one process argument.
const KimiPromptArgumentBytes = 120 * 1024
