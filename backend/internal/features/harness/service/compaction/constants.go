package compaction

// defaultBytesPerToken is the estimate DefaultRules measure a receiver
// without a known tokenizer at. Text averages about four bytes per token;
// three counts high, so an estimated handoff errs toward compacting.
const defaultBytesPerToken = 3
