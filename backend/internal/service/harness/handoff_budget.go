package harness

// HandoffBudgetTokens reserves a quarter of the advertised window for native
// instructions, tools and output. Unknown models get an explicit input policy
// without advertising a context window the provider did not report.
func HandoffBudgetTokens(contextWindow int) int {
	if contextWindow <= 0 {
		return 4096
	}
	return contextWindow/4*3 + contextWindow%4*3/4
}

// Kimi transports its entire prompt in one process argument.
const KimiPromptArgumentBytes = 120 * 1024
