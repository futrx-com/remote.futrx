package service

import (
	"context"
	"errors"
	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// Authorizer decides a permission check for the actor on the context.
type Authorizer interface {
	Require(context.Context, permission.Check) error
}

// PermissionDefinitions registers the chat permissions: creating or forking
// a chat outside any project, and in a project.
func PermissionDefinitions() []permission.Definition {
	return []permission.Definition{
		{Key: chat.PermissionHostCreate, Description: "Create or fork a host chat.", Scopes: []permission.ScopeKind{permission.ScopePlatform}, Baseline: permission.BaselineAuthenticated, Delegable: true},
		{Key: chat.PermissionProjectCreate, Description: "Create or fork a project chat.", Scopes: []permission.ScopeKind{permission.ScopeProject}, Baseline: permission.BaselineProjectMember, Delegable: true},
	}
}

// WithAuthorizer decides who may create and fork chats. Without one, only
// the system may.
func WithAuthorizer(authorizer Authorizer) Option {
	return func(s *Service) {
		if authorizer != nil {
			s.authorizer = authorizer
		}
	}
}

// IsPermissionDenied reports whether err refused the caller: a permission
// check denied them, or there was no actor to check. Transport answers 403
// for it without importing core/access.
func IsPermissionDenied(err error) bool {
	return errors.Is(err, permission.ErrDenied) || errors.Is(err, permission.ErrActorRequired)
}
