package storage

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

var _ service.SessionRegistryStore = (*SessionStore)(nil)

// SessionStore keeps per-account session registry state: SecurityPreferences
// (single-active-session, history, recovery-code-alert toggles), the active
// session id, bounded sign-in history, and any pending security alert. One
// JSON file per account at <dataDir>/sessions/<sha256-hex(email)>.json, mode
// 0600. An account that has never turned on any of the three preference flags
// simply has no file - Get returns (nil, nil), which is the correct "nothing
// enabled" state, not an error.
type SessionStore struct {
	*accountRecords[service.SessionRegistryRecord]
}

// NewSessionStore returns a SessionStore that keeps its files in dataDir, creating the
// folder if it is missing.
func NewSessionStore(dataDir string) (*SessionStore, error) {
	records, err := newAccountRecords[service.SessionRegistryRecord](
		dataDir,
		auth.SessionsDir,
		"session registry record",
	)
	if err != nil {
		return nil, err
	}
	return &SessionStore{
		accountRecords: records,
	}, nil
}
