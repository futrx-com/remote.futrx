package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// signedToken is what a token says that this server signed instead of
// remembering it. It is of use only in the project's own container.
type signedToken struct {
	projectID vault.ProjectID
	// expires is zero for the lasting address of a project.
	expires time.Time
}

// signer makes and checks signed tokens. Another process of this server, such
// as the one that replaces containers during an update, makes valid ones too.
type signer struct {
	sign func(text string, create bool) (string, error)
	now  func() time.Time
}

// lasting returns the token of the project's lasting address. It is
// vault.ErrUnreadable when there is no encryption key.
func (s signer) lasting(id vault.ProjectID) (string, error) {
	signature, err := s.sign(lastingText(id), false)
	if err != nil {
		return "", err
	}
	return vault.ProjectTokenKind + "-" + string(id) + "-" + signature, nil
}

// setup returns a new token for one run of the project's setup script.
func (s signer) setup(id vault.ProjectID) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	body := fmt.Sprintf("%s-%s-%d-%s", vault.SetupTokenKind, id, s.now().Add(vault.SetupTTL).Unix(), hex.EncodeToString(nonce))
	signature, err := s.sign(body, false)
	if err != nil {
		return "", err
	}
	return body + "-" + signature, nil
}

// keyID returns a name for the encryption key that does not reveal it, or
// vault.ErrUnreadable when there is no key, unless create makes one.
func (s signer) keyID(create bool) (string, error) {
	return s.sign("name of the vault key", create)
}

// check returns what token says when this server signed it.
func (s signer) check(token string) (signedToken, bool) {
	kind, rest, _ := strings.Cut(token, "-")
	name, rest, _ := strings.Cut(rest, "-")
	signed := signedToken{projectID: vault.ProjectID(name)}
	if !project.ValidID(signed.projectID) {
		return signedToken{}, false
	}
	text, signature := "", ""
	switch kind {
	case vault.ProjectTokenKind:
		text, signature = lastingText(signed.projectID), rest
	case vault.SetupTokenKind:
		// The signature itself may contain the separator.
		parts := strings.SplitN(rest, "-", 3)
		if len(parts) != 3 {
			return signedToken{}, false
		}
		seconds, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return signedToken{}, false
		}
		signed.expires = time.Unix(seconds, 0)
		text, signature = strings.TrimSuffix(token, "-"+parts[2]), parts[2]
	default:
		return signedToken{}, false
	}
	expected, err := s.sign(text, false)
	return signed, err == nil && subtle.ConstantTimeCompare([]byte(signature), []byte(expected)) == 1
}

// lastingText is what the signature in a project's lasting address signs.
func lastingText(id vault.ProjectID) string {
	return "lasting address of project " + string(id)
}
