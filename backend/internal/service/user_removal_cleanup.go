package service

import (
	"context"
	"errors"
	"fmt"

	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

type removedUserProjectAccess interface {
	List(ctx context.Context) ([]project.Meta, error)
	RemoveAccess(ctx context.Context, projectID project.ID, email string) error
}

type removedUserPermissions interface {
	RemoveUserPolicy(ctx context.Context, email string) error
}

// removedUserSubscriptions forgets every push device of an account. The push
// service implements it.
type removedUserSubscriptions interface {
	UnsubscribeAll(ctx context.Context, email string) error
}

// removedUserSecurityState is per-account security state keyed by email, held
// in its own store and discarded wholesale with the account. Both the
// two-factor enrollment (TOTP secret and recovery-code hashes) and the session
// registry entry (active session id, sign-in history, pending recovery-code
// alert) expose exactly this shape.
type removedUserSecurityState interface {
	Delete(ctx context.Context, email string) error
}

// securityStateFunc adapts one of the auth service's per-account delete
// methods to removedUserSecurityState.
type securityStateFunc func(ctx context.Context, email string) error

// Delete calls f.
func (f securityStateFunc) Delete(ctx context.Context, email string) error {
	return f(ctx, email)
}

// userRemovalCleanup removes identity-keyed authorization, delivery, and
// security state before the user record disappears. Each operation is
// idempotent, allowing a failed removal to be retried without restoring
// already-revoked access.
type userRemovalCleanup struct {
	credentials     removedUserSecurityState
	projects        removedUserProjectAccess
	permissions     removedUserPermissions
	subscriptions   removedUserSubscriptions
	twoFactor       removedUserSecurityState
	sessionRegistry removedUserSecurityState
}

func (c userRemovalCleanup) CleanupRemovedUser(ctx context.Context, email string) error {
	// Removing a user revokes their access whatever the removing caller may
	// manage, so cleanup is trusted internal work.
	ctx = servicepermission.ContextWithSystemActor(ctx)
	var cleanupErrors []error
	if c.projects != nil {
		projects, err := c.projects.List(ctx)
		if err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("list projects for user cleanup: %w", err))
		} else {
			for _, project := range projects {
				if err := c.projects.RemoveAccess(ctx, project.ID, email); err != nil {
					cleanupErrors = append(cleanupErrors, fmt.Errorf("remove access to project %s: %w", project.ID, err))
				}
			}
		}
	}
	if c.permissions != nil {
		if err := c.permissions.RemoveUserPolicy(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove permission assignments: %w", err))
		}
	}
	if c.subscriptions != nil {
		if err := c.subscriptions.UnsubscribeAll(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove push subscriptions: %w", err))
		}
	}
	if c.credentials != nil {
		if err := c.credentials.Delete(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove account credential: %w", err))
		}
	}
	if c.twoFactor != nil {
		if err := c.twoFactor.Delete(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove two-factor enrollment: %w", err))
		}
	}
	if c.sessionRegistry != nil {
		if err := c.sessionRegistry.Delete(ctx, email); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("remove session registry entry: %w", err))
		}
	}
	return errors.Join(cleanupErrors...)
}
