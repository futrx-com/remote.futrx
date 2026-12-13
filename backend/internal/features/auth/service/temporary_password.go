package service

import (
	"crypto/rand"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"io"
	"strings"
)

// GenerateTemporaryPassword returns 20 random symbols grouped as
// XXXXX-XXXXX-XXXXX-XXXXX, about 99 bits of entropy.
func GenerateTemporaryPassword() (string, error) {
	return generateTemporaryPassword(rand.Reader)
}

// generateTemporaryPassword reads unbiased symbols from source.
func generateTemporaryPassword(source io.Reader) (string, error) {
	var password strings.Builder
	password.Grow(auth.TemporaryPasswordSymbols + auth.TemporaryPasswordSymbols/auth.TemporaryPasswordGroup)
	buf := make([]byte, auth.TemporaryPasswordSymbols)
	for symbols := 0; symbols < auth.TemporaryPasswordSymbols; {
		if _, err := io.ReadFull(source, buf[:auth.TemporaryPasswordSymbols-symbols]); err != nil {
			return "", fmt.Errorf("generate temporary password: %w", err)
		}
		for _, b := range buf[:auth.TemporaryPasswordSymbols-symbols] {
			if int(b) >= auth.TemporaryPasswordAcceptBelow {
				continue
			}
			if symbols > 0 && symbols%auth.TemporaryPasswordGroup == 0 {
				password.WriteByte('-')
			}
			password.WriteByte(auth.TemporaryPasswordAlphabet[int(b)%len(auth.TemporaryPasswordAlphabet)])
			symbols++
		}
	}
	return password.String(), nil
}
