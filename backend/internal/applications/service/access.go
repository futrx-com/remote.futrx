package service

import (
	"github.com/futrx-com/remote.futrx.com/internal/applications"
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// requireAdmin returns applications.ErrAdminRequired unless caller is an
// administrator.
func requireAdmin(caller coreaccess.Caller) error {
	if !caller.IsAdmin {
		return applications.ErrAdminRequired
	}
	return nil
}
