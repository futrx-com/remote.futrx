package service

import (
	"errors"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// PermissionDefinitions registers the chat permissions: creating or forking
// a chat outside any project, and in a project.
func PermissionDefinitions() []coreaccess.Definition {
	return []coreaccess.Definition{
		{Key: chat.PermissionHostCreate, Description: "Create or fork a host chat.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopePlatform}, Baseline: coreaccess.BaselineAuthenticated, Delegable: true},
		{Key: chat.PermissionProjectCreate, Description: "Create or fork a project chat.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineProjectMember, Delegable: true},
	}
}

// IsPermissionDenied reports whether err refused the caller: a permission
// check denied them, or there was no actor to check. Transport answers 403
// for it without importing core/access.
func IsPermissionDenied(err error) bool {
	return errors.Is(err, coreaccess.ErrDenied) || errors.Is(err, coreaccess.ErrActorRequired)
}
