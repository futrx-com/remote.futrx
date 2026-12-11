package service

import (
	"errors"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// sharePassCodec signs and verifies SharePass cookie values.
type sharePassCodec struct {
	payload SignedPayload[SharePass]
}

// SharePass is the payload of the preview share cookie: which preview host
// and port the visitor may see, which share link granted it, and when that
// stops.
type SharePass struct {
	Slug    string `json:"slug"`
	Port    int    `json:"port"`
	ShareID string `json:"sid"`
	Exp     int64  `json:"exp"`
}

// newSharePassCodec returns a sharePassCodec that signs with key under
// auth.SharePassDomain.
func newSharePassCodec(key []byte) *sharePassCodec {
	return &sharePassCodec{payload: SignedPayload[SharePass]{key: key, domain: auth.SharePassDomain}}
}

// sign returns the signed cookie value for pass.
func (c *sharePassCodec) sign(pass SharePass) string {
	return c.payload.Sign(pass)
}

// verify authenticates a cookie value. Expiry is enforced by signedPayload;
// the completeness check below is this payload's own, because a pass missing
// its slug or port would authorise nothing and is a bug rather than a denial.
func (c *sharePassCodec) verify(value string) (*SharePass, error) {
	if value == "" {
		return nil, errors.New("missing share cookie")
	}
	pass, err := c.payload.Verify(value)
	if err != nil {
		return nil, err
	}
	if pass.Slug == "" || pass.Port == 0 || pass.ShareID == "" {
		return nil, errors.New("incomplete share pass")
	}
	return &pass, nil
}

// expired reports whether the share pass's expiry has passed at now.
func (s SharePass) expired(now time.Time) bool { return now.Unix() > s.Exp }
