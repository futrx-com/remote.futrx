package auth

import "time"

// SetupTokenRecord is the durable half of the first-boot setup token. Only
// the hash is persisted, so a leaked data directory yields nothing usable -
// the plaintext exists solely in the terminal output that printed it once.
// Used is set after a claim consumes the token, which is what makes a token
// single-use even before it expires.
type SetupTokenRecord struct {
	Hash      string
	ExpiresAt time.Time
	Used      bool
}
