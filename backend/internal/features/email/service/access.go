package service

import (
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
)

// requireAdmin returns ErrAdminRequired unless the caller is an
// administrator. Reading or changing the SMTP configuration and sending a
// test email are administrator-only.
func requireAdmin(c coreaccess.Caller) error {
	if !c.IsAdmin {
		return email.ErrAdminRequired
	}
	return nil
}
