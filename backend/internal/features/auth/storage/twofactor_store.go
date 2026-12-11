package storage

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

var _ service.TwoFactorStore = (*TwoFactorStore)(nil)

// TwoFactorStore keeps per-account TOTP enrollment. One JSON file per enrolled
// account at <dataDir>/twofactor/<sha256-hex(email)>.json, mode 0600. An
// account that has never enrolled simply has no file - Get returns (nil,
// nil), which is the correct "2FA not enabled" state, not an error.
type TwoFactorStore struct {
	*accountRecords[service.TwoFactorRecord]
}

// NewTwoFactorStore returns a TwoFactorStore that keeps its files in dataDir, creating the
// folder if it is missing.
func NewTwoFactorStore(dataDir string) (*TwoFactorStore, error) {
	records, err := newAccountRecords[service.TwoFactorRecord](
		dataDir,
		auth.TwoFactorDir,
		"two-factor record",
	)
	if err != nil {
		return nil, err
	}
	return &TwoFactorStore{
		accountRecords: records,
	}, nil
}
