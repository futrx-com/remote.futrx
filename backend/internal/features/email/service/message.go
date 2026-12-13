package service

import (
	"net/mail"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
)

// Message is one outbound email. There is no From: the sender identity comes
// from the configured SMTP account, never from the caller. When HTMLBody is
// non-empty the sender builds a multipart/alternative message with both a
// text/plain fallback (Body) and a text/html part (HTMLBody).
type Message struct {
	To       string
	Subject  string
	Body     string
	HTMLBody string
}

// NormalizeAddress trims and lowercases addr, then requires it to parse as a
// bare envelope address. A display-name form such as "Name <a@b.com>" is
// rejected by design: the stored and addressed value is an envelope address,
// not a header. Used for both message recipients and an SMTP configuration's
// sender address.
func NormalizeAddress(addr string) (string, error) {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" {
		return "", email.ErrInvalidAddress
	}
	parsed, err := mail.ParseAddress(addr)
	if err != nil || parsed.Address != addr {
		return "", email.ErrInvalidAddress
	}
	return addr, nil
}
