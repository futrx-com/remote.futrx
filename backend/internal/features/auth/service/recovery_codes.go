package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// GenerateRecoveryCodes returns n freshly generated, unique, grouped
// recovery codes (e.g. "ABCD-EFGH-JKMN"), each carrying ~60 bits of
// server-chosen entropy.
func GenerateRecoveryCodes(n int) ([]string, error) {
	codes := make([]string, 0, n)
	seen := make(map[string]struct{}, n)
	for len(codes) < n {
		code, err := generateOneRecoveryCode()
		if err != nil {
			return nil, err
		}
		if _, dup := seen[code]; dup {
			continue
		}
		seen[code] = struct{}{}
		codes = append(codes, code)
	}
	return codes, nil
}

// generateOneRecoveryCode returns one random recovery code: groups of
// characters from auth.RecoveryCodeAlphabet joined by "-".
func generateOneRecoveryCode() (string, error) {
	groups := make([]string, auth.RecoveryCodeGroups)
	for g := range groups {
		buf := make([]byte, auth.RecoveryCodeGroupLen)
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("generate recovery code: %w", err)
		}
		chars := make([]byte, auth.RecoveryCodeGroupLen)
		for i, b := range buf {
			chars[i] = auth.RecoveryCodeAlphabet[int(b)%len(auth.RecoveryCodeAlphabet)]
		}
		groups[g] = string(chars)
	}
	return strings.Join(groups, "-"), nil
}

// normalizeRecoveryCode makes hashing/comparison tolerant of whitespace and
// case, since users may type or paste codes inconsistently.
func normalizeRecoveryCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// HashRecoveryCode returns the SHA-256 hex digest of the normalized code.
// Recovery codes are hashed with SHA-256, not argon2id like passwords: they
// carry ~60 bits of server-chosen entropy (not human-chosen), so a slow KDF
// adds cost without adding real offline-guessing resistance, and a login
// checks a candidate against up to ten stored hashes.
func HashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(normalizeRecoveryCode(code)))
	return hex.EncodeToString(sum[:])
}

// ConsumeRecoveryCode checks candidate against hashes using a constant-time
// comparison per entry. On a match it returns the remaining hashes with the
// matched one removed (so the code cannot be reused) and ok=true.
func ConsumeRecoveryCode(hashes []string, candidate string) (remaining []string, ok bool) {
	want := HashRecoveryCode(candidate)
	matchedIndex := -1
	for i, h := range hashes {
		if subtle.ConstantTimeCompare([]byte(h), []byte(want)) == 1 {
			matchedIndex = i
		}
	}
	if matchedIndex == -1 {
		return hashes, false
	}
	remaining = make([]string, 0, len(hashes)-1)
	remaining = append(remaining, hashes[:matchedIndex]...)
	remaining = append(remaining, hashes[matchedIndex+1:]...)
	return remaining, true
}
