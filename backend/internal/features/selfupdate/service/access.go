package service

import (
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate"
)

// requireAdmin returns ErrAdminRequired unless the caller is an
// administrator. Every part of the update flow is administrator-only.
func requireAdmin(c coreaccess.Caller) error {
	if !c.IsAdmin {
		return selfupdate.ErrAdminRequired
	}
	return nil
}
