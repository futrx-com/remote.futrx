package auth

// TwoFactorRecord is the persisted state of one account's TOTP enrollment:
// the raw secret (plaintext at rest - see plan Deviations, it must be
// recoverable to recompute HMAC codes) and the remaining recovery-code
// hashes.
type TwoFactorRecord struct {
	Secret             []byte   `json:"secret"`
	RecoveryCodeHashes []string `json:"recoveryCodeHashes"`
	EnabledAt          int64    `json:"enabledAt"`
	// LastUsedTOTPCounter is the time-step counter of the most recent code
	// accepted for a sign-in, so the same code cannot be replayed inside its
	// validity window. Zero for records written before replay tracking
	// existed, which simply means the next code is unconstrained.
	LastUsedTOTPCounter uint64 `json:"lastUsedTotpCounter,omitempty"`
}
