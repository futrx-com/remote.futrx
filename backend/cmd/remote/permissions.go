package main

import (
	"context"
	"log"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	harnessoptions "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/options"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess/service"
)

// projectMembership adapts the project service's membership read to the
// permission layer's membership port, so the evaluator does not import the
// project service.
type projectMembership struct {
	projects projectMembers
}

// projectMembers says whether an email is on a project's membership list. The
// project service implements it without an authorization check.
type projectMembers interface {
	HasAccess(ctx context.Context, id project.ID, email string) (bool, error)
}

// permissionDefinitions is the complete code-owned permission catalog. Each
// owning service exports its definitions from a permissions.go file; add its
// group here so the registry validates them together.
func permissionDefinitions() [][]rbac.Definition {
	return [][]rbac.Definition{
		rbac.ManagementDefinitions(),
		projectservice.PermissionDefinitions(),
		workspaceaccessservice.PermissionDefinitions(),
		chatservice.PermissionDefinitions(),
		harnessauth.PermissionDefinitions(),
		harnessoptions.PermissionDefinitions(),
	}
}

// registerApplicationPermissions registers the permissions every application
// in the catalog declares.
func registerApplicationPermissions(
	target applicationsservice.ApplicationPermissionRegistry,
	catalog applicationsservice.Registry,
) error {
	list := catalog.List()
	definitions := applicationsservice.PermissionDefinitions(list)
	if err := target.ReplaceApplicationDefinitions(definitions); err != nil {
		return err
	}
	declaring := 0
	for _, application := range list {
		if len(application.Permissions) > 0 {
			declaring++
		}
	}
	log.Printf("applications: registered %d permission keys from %d applications declaring permissions", len(definitions), declaring)
	return nil
}

// newPermissionService builds the permission service from the code-owned
// registry, the persisted policy, and the identity and membership ports. It
// fails on a policy that is unreadable or names an unregistered permission.
func newPermissionService(
	ctx context.Context,
	dataDir string,
	identity rbac.IdentityDirectory,
	members rbac.ProjectMembership,
) (*rbac.Service, error) {
	registry, err := rbac.NewRegistry(permissionDefinitions()...)
	if err != nil {
		return nil, err
	}
	return rbac.OpenService(
		ctx, dataDir, registry, identity, members,
		rbac.WithBuiltinAdminRole(),
		rbac.WithBuiltinMemberRole(harnessauth.PermissionAccountUse),
	)
}

// HasAccess normalizes the caller's email before checking project membership.
func (m projectMembership) HasAccess(ctx context.Context, projectID string, email string) (bool, error) {
	if m.projects == nil {
		return false, nil
	}
	email = rbac.NormalizeEmail(email)
	if email == "" {
		return false, nil
	}
	return m.projects.HasAccess(ctx, project.ID(projectID), email)
}
