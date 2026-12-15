package service

import (
	"context"
	"errors"
	"fmt"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// removedUserProjectAccess lists projects and removes a member from one. The
// project service implements it.
type removedUserProjectAccess interface {
	List(ctx context.Context) ([]project.Meta, error)
	RemoveAccess(ctx context.Context, projectID project.ID, email string) error
}

// removedUserPermissions removes every role assignment of an account. The
// permission service implements it.
type removedUserPermissions interface {
	RemoveUserPolicy(ctx context.Context, email string) error
}

// removedUserSubscriptions forgets every push device of an account. The push
// service implements it.
type removedUserSubscriptions interface {
	UnsubscribeAll(ctx context.Context, email string) error
}

// AccountCleanup revokes resources tied to a user's email before deletion.
// Each operation is idempotent, allowing a failed removal to be retried
// without restoring already-revoked access.
type AccountCleanup struct {
	Accounts interface {
		RemoveUserAccounts(context.Context, string) error
	}
	Projects        removedUserProjectAccess
	Permissions     removedUserPermissions
	Subscriptions   removedUserSubscriptions
	DeleteTwoFactor func(context.Context, string) error
	DeleteSession   func(context.Context, string) error
}

// CleanupRemovedUser revokes everything keyed to email: project memberships,
// role assignments, push devices, the two-factor enrollment, and the session
// registry entry. It carries on past a step that fails and reports every
// failure.
func (c AccountCleanup) CleanupRemovedUser(ctx context.Context, email string) error {
	// Removing a user revokes their access whatever the removing caller may
	// manage, so cleanup is trusted internal work.
	ctx = coreaccess.ContextWithSystemActor(ctx)
	var cleanupErrors []error
	if c.Accounts != nil {
		if err := c.Accounts.RemoveUserAccounts(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("release harness accounts: %w", err))
		}
	}
	if c.Projects != nil {
		projects, err := c.Projects.List(ctx)
		if err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("list projects for user cleanup: %w", err))
		} else {
			for _, project := range projects {
				if err := c.Projects.RemoveAccess(ctx, project.ID, email); err != nil {
					cleanupErrors = append(cleanupErrors, fmt.Errorf("remove access to project %s: %w", project.ID, err))
				}
			}
		}
	}
	if c.Permissions != nil {
		if err := c.Permissions.RemoveUserPolicy(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove permission assignments: %w", err))
		}
	}
	if c.Subscriptions != nil {
		if err := c.Subscriptions.UnsubscribeAll(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove push subscriptions: %w", err))
		}
	}
	if c.DeleteTwoFactor != nil {
		if err := c.DeleteTwoFactor(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove two-factor enrollment: %w", err))
		}
	}
	if c.DeleteSession != nil {
		if err := c.DeleteSession(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove session registry entry: %w", err))
		}
	}
	return errors.Join(cleanupErrors...)
}
