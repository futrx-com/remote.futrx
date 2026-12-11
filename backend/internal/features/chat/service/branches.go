package service

import "context"

// BranchRewinder moves the active branch without loading its retained events.
type BranchRewinder interface {
	RewindBranch(context.Context, ID, int64) error
}

// HistoryVersionSource names the chat's active branch, which changes when a
// rewind replaces it.
type HistoryVersionSource interface {
	HistoryVersion(context.Context, ID) (string, error)
}

// IdleChatMutator serializes branch changes against starting a run.
type IdleChatMutator interface {
	MutateIdle(ID, func() error) error
}

// WithBranchRewinder rewinds a chat by moving its active branch rather than
// truncating its events.
func WithBranchRewinder(rewinder BranchRewinder) Option {
	return func(s *Service) { s.branchRewinder = rewinder }
}
