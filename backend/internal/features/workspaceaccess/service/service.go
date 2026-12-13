// Package service is the workspace access feature's business logic: whether
// the actor in a request may use a workspace tool (terminal, files, Git,
// browser) or open the IDE, in a project or in a chat outside any project,
// and the permission definitions those checks rely on.
//
// It stores no policy and mints no actors. The actor travels in the context,
// and the Authorizer the wiring supplies decides.
//
// The feature's constants are in the workspaceaccess package one folder up.
// Code outside the feature imports this package as workspaceaccessservice.
package service

import (
	"context"
	"fmt"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// Service answers the workspace permission checks with the authorizer it was
// built with. A nil *Service behaves like one built without an authorizer, so
// a consumer that was never given one fails closed.
type Service struct {
	authorizer Authorizer
}

// Authorizer decides one permission check for the actor carried by the
// context. *coreaccess.Service implements it.
type Authorizer interface {
	Require(ctx context.Context, check coreaccess.Check) error
}

// New builds a Service that asks authorizer. Without an authorizer the tools
// are denied to everyone and the IDE admits only the system actor.
func New(authorizer Authorizer) *Service {
	return &Service{authorizer: authorizer}
}

// PermissionDefinitions declares every permission this feature checks: the
// IDE's, then each workspace tool's. The composition root registers them
// before it builds the authorizer a Service wraps, so this is a function and
// not a method.
func PermissionDefinitions() []coreaccess.Definition {
	definitions := ide().definitions()
	for _, t := range tools() {
		definitions = append(definitions, t.definitions()...)
	}
	return definitions
}

// RequireTool returns nil when the actor in ctx may use the workspace tool
// called name (such as workspaceaccess.Files) in projectID, or in chats
// outside any project when projectID is empty. Without an authorizer it
// returns coreaccess.ErrDenied. A name that is not a workspace tool wraps
// coreaccess.ErrUnknownPermission and asks nobody.
func (s *Service) RequireTool(ctx context.Context, name, projectID string) error {
	if s == nil || s.authorizer == nil {
		return coreaccess.ErrDenied
	}
	t, ok := findTool(name)
	if !ok {
		return fmt.Errorf("%w: workspace tool %q", coreaccess.ErrUnknownPermission, name)
	}
	return s.authorizer.Require(ctx, t.check(projectID))
}

// RequireIDE returns nil when the actor in ctx may open the IDE of projectID,
// or open files from a chat outside any project when projectID is empty. It
// guards both the IDE application and the IDE preview port. Without an
// authorizer it falls back to coreaccess.SystemOnlyAuthorizer, which admits only
// trusted system work.
func (s *Service) RequireIDE(ctx context.Context, projectID string) error {
	var authorizer Authorizer = coreaccess.SystemOnlyAuthorizer{}
	if s != nil && s.authorizer != nil {
		authorizer = s.authorizer
	}
	return authorizer.Require(ctx, ide().check(projectID))
}
