package compaction

// Tokenizer names an official tokenizer that Remote ships, such as
// TokenizerKimi, so a handoff counts a model's tokens exactly instead of
// estimating them.
type Tokenizer string

// Known reports whether Remote ships t.
func (t Tokenizer) Known() bool {
	return t == TokenizerO200kBase || t == TokenizerKimi
}
