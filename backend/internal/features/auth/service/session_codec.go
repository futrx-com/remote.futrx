package service

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// SessionCodec owns the signed session representation. Its methods stay
// package-private so Service remains the supported authentication facade.
type SessionCodec struct {
	payload SignedPayload[Session]
}

// NewSessionCodec returns a SessionCodec that signs sessions with key.
func NewSessionCodec(key []byte) *SessionCodec {
	// The empty domain is intentional: it reproduces the pre-domain MAC, so
	// sessions issued before domain separation existed keep verifying. Every
	// other payload type must use a distinct, non-empty domain.
	return &SessionCodec{payload: NewSessionPayload(key)}
}

// Sign returns a signed session cookie value for user and sid, valid for
// auth.SessionDuration from now.
func (c *SessionCodec) Sign(user User, sid string) string {
	now := time.Now()
	session := Session{
		Email:        user.Email,
		Sub:          user.Sub,
		Iat:          now.Unix(),
		IssuedAtNano: now.UnixNano(),
		Exp:          now.Add(auth.SessionDuration).Unix(),
		SID:          sid,
	}
	return c.payload.Sign(session)
}

// Verify checks value's signature and expiry and returns the decoded session.
func (c *SessionCodec) Verify(value string) (*Session, error) {
	session, err := c.payload.Verify(value)
	if err != nil {
		return nil, err
	}
	return &session, nil
}
