package compaction

// defaultBytesPerToken is the estimate DefaultRules measure a receiver
// without a known tokenizer at. Text averages about four bytes per token;
// three counts high, so an estimated handoff errs toward compacting.
const defaultBytesPerToken = 3

// The fallbacks a handoff can take when the history does not fit the
// receiver; HandoffRules.Fallbacks orders them.
const (
	// FallbackCompactGiver compacts the giver's session natively, on a fork,
	// when the giver's CLI can.
	FallbackCompactGiver HandoffFallback = "compact-giver"
	// FallbackCompactReceiver compacts the history on a trial session of the
	// receiver, when the receiver's CLI can.
	FallbackCompactReceiver HandoffFallback = "compact-receiver"
	// FallbackTrim drops the oldest history, whole turns at a time.
	FallbackTrim HandoffFallback = "trim"
)
