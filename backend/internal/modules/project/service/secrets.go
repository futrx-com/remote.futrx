package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// SecretsRepository is the storage port for project secrets. Implementations
// must persist atomically; concurrent callers from different goroutines are
// serialized.
type SecretsRepository interface {
	// LockChanges keeps every other holder, also in another process of the
	// server, from changing the project's variables until the returned
	// function is called.
	LockChanges(ctx context.Context, projectID project.ID) (func(), error)
	WriteWorkspaceEnv(cwd string, secrets []project.Secret) error
	List(ctx context.Context, projectID project.ID) ([]project.Secret, error)
	Set(ctx context.Context, projectID project.ID, key, value string) (project.Secret, error)
	Delete(ctx context.Context, projectID project.ID, key string) error
	DeleteAll(ctx context.Context, projectID project.ID) error
}

// ValidSecretKey allows POSIX-style env var names: [A-Za-z_][A-Za-z0-9_]*.
// We're strict here so injection into `lxc exec --env KEY=VAL` is always
// safe — no spaces, no '=', no control characters.
func ValidSecretKey(k string) bool {
	if k == "" || len(k) > 128 {
		return false
	}
	for i, r := range k {
		switch {
		case r >= 'A' && r <= 'Z':
		case r >= 'a' && r <= 'z':
		case r == '_':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}
