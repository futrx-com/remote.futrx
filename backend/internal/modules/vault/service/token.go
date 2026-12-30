package service

import (
	"crypto/subtle"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// signer makes and checks the tokens in the projects' gateway addresses. This
// server signs a token instead of remembering it, so it stays the same after
// a restart, and another process of the server, such as the one that replaces
// containers during an update, makes the same one.
type signer struct {
	sign func(text string, create bool) (string, error)
}

// token returns the token of the project. It is vault.ErrUnreadable when
// there is no encryption key.
func (s signer) token(id vault.ProjectID) (string, error) {
	signature, err := s.sign(tokenText(id), false)
	if err != nil {
		return "", err
	}
	return tokenStart(id) + signature, nil
}

// project returns the project whose token this is. It is
// vault.ErrInvalidAddress when this server did not sign it.
func (s signer) project(token string) (vault.ProjectID, error) {
	_, rest, _ := strings.Cut(token, "-")
	name, signature, _ := strings.Cut(rest, "-")
	id := vault.ProjectID(name)
	if !project.ValidID(id) || !strings.HasPrefix(token, tokenStart(id)) {
		return "", vault.ErrInvalidAddress
	}
	expected, err := s.sign(tokenText(id), false)
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(signature), []byte(expected)) != 1 {
		return "", vault.ErrInvalidAddress
	}
	return id, nil
}

// keyID returns a name for the encryption key that does not reveal it, or
// vault.ErrUnreadable when there is no key, unless create makes one.
func (s signer) keyID(create bool) (string, error) {
	return s.sign("name of the vault key", create)
}

// tokenStart is what stands before the signature in a project's token.
func tokenStart(id vault.ProjectID) string { return "project-" + string(id) + "-" }

// tokenText is what the signature in a project's token signs.
func tokenText(id vault.ProjectID) string { return "lasting address of project " + string(id) }
