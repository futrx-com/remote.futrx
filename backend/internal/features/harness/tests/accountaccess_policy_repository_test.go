package tests

import (
	"context"
	"sync"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// accountaccessMemoryPolicyRepository keeps the permission policy in memory the way the
// file store keeps it on disk: a mutation without audit events changes
// nothing, and a policy service opened again on the same repository sees every
// saved change.
type accountaccessMemoryPolicyRepository struct {
	mu    sync.Mutex
	state rbac.State
}

func (r *accountaccessMemoryPolicyRepository) Load(ctx context.Context) (rbac.State, error) {
	if err := ctx.Err(); err != nil {
		return rbac.State{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.Clone(), nil
}

func (r *accountaccessMemoryPolicyRepository) Mutate(ctx context.Context, change func(rbac.State) (rbac.State, []rbac.AuditEvent, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	next, events, err := change(r.state.Clone())
	if err != nil || len(events) == 0 {
		return err
	}
	if err := next.ValidateStructure(); err != nil {
		return err
	}
	r.state = next.Clone()
	return nil
}
