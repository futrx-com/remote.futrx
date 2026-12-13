package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"golang.org/x/crypto/argon2"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// HashPassword returns an encoded Argon2id hash of password with a random
// salt. It returns auth.ErrPasswordTooShort or auth.ErrPasswordTooLong when
// password is outside the allowed length.
func HashPassword(password string) (string, error) {
	if utf8.RuneCountInString(password) < auth.PasswordMinRunes {
		return "", auth.ErrPasswordTooShort
	}
	if len(password) > auth.PasswordMaxBytes {
		return "", auth.ErrPasswordTooLong
	}

	salt := make([]byte, auth.ArgonSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	hash := argon2.IDKey(
		[]byte(password),
		salt,
		auth.ArgonIterations,
		auth.ArgonMemoryKiB,
		auth.ArgonParallelism,
		auth.ArgonKeyBytes,
	)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		auth.ArgonMemoryKiB,
		auth.ArgonIterations,
		auth.ArgonParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword reports whether password matches the encoded Argon2id hash,
// comparing in constant time. It errors on a malformed hash or unsafe
// parameters, and returns false for an over-long password.
func VerifyPassword(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("invalid password hash format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("invalid Argon2 version")
	}
	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, errors.New("invalid Argon2 parameters")
	}
	if memory < 7*1024 || memory > 256*1024 || iterations < 1 || iterations > 10 || parallelism < 1 || parallelism > 16 {
		return false, errors.New("unsafe Argon2 parameters")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return false, errors.New("invalid password salt")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false, errors.New("invalid password hash")
	}
	if len(password) > auth.PasswordMaxBytes {
		return false, nil
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
