package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// mover moves the secrets agents can read into the vault, once per server.
type mover struct {
	repo       Repository
	state      StateRepository
	projects   Projects
	readSetup  func(folder string) (string, error)
	updating   func() bool
	signer     signer
	containers *containers
	address    func(token, key string) string
	record     func(ctx context.Context, action string, id vault.ProjectID, meta coreaudit.Meta, err error)
	now        func() time.Time
}

// run picks the secrets to move the first time, and moves those that are
// still where agents can read them. An error means that some are left; they
// work as before.
func (m *mover) run(ctx context.Context) error {
	state, err := m.state.Load()
	if err != nil || state.Planned && len(state.Pending) == 0 {
		return err
	}
	if m.updating() {
		return vault.ErrUpdating
	}
	projects, err := m.projects.List(ctx)
	if err != nil {
		return err
	}
	pending := state.Pending
	if !state.Planned {
		pending = m.plan(ctx, projects)
		if err := m.state.Update(func(state *vault.State) { state.Planned, state.Pending = true, pending }); err != nil {
			return err
		}
	}
	if len(pending) == 0 {
		return nil
	}
	// Behind some networks a container's requests arrive from a public
	// address and are refused. Nothing may depend on the gateway there.
	if err := m.checkReachable(ctx, projects); err != nil {
		return err
	}
	var failed []error
	for id, keys := range pending {
		if err := m.moveProject(ctx, id, keys); err != nil {
			failed = append(failed, fmt.Errorf("project %s: %w", id, err))
		}
	}
	return errors.Join(failed...)
}

// plan returns the keys of the secrets to move, by project. A project whose
// secrets cannot be read has none that work.
func (m *mover) plan(ctx context.Context, projects []project.Meta) map[vault.ProjectID][]string {
	plan := map[vault.ProjectID][]string{}
	for _, meta := range projects {
		readable, err := m.projects.ReadableSecrets(ctx, meta.ID)
		if err != nil {
			log.Printf("vault: the secrets of project %s stay where they are, because they cannot be read: %v", meta.ID, err)
			continue
		}
		for _, next := range m.pick(meta, readable) {
			plan[meta.ID] = append(plan[meta.ID], next.secret.Key)
		}
	}
	return plan
}

// pick returns those of a project's readable secrets that can move.
func (m *mover) pick(meta project.Meta, readable []project.Secret) []move {
	if len(readable) == 0 {
		return nil
	}
	setup, err := m.readSetup(meta.Cwd)
	if err != nil {
		// Whether the move would break it is unknown.
		log.Printf("vault: the secrets of project %s stay readable, because its setup script cannot be read: %v", meta.ID, err)
		return nil
	}
	return planMoves(readable, setup)
}

// checkReachable makes sure that a container's requests arrive here as such,
// by having a running one send a request that names no secret. Only its
// arrival counts: what the container reports may be made up.
func (m *mover) checkReachable(ctx context.Context, projects []project.Meta) error {
	err := vault.ErrUnreachable
	probes := 0
	for _, meta := range projects {
		if m.containers.hasArrived() {
			return nil
		}
		if meta.Status != project.StatusRunning || probes == vault.MoveProbes {
			continue
		}
		probes++
		token, tokenErr := m.signer.lasting(meta.ID, true)
		if tokenErr != nil {
			return tokenErr
		}
		if requestErr := m.projects.RequestFromContainer(ctx, meta.ID, m.address(token, "")); requestErr != nil {
			err = fmt.Errorf("%w: %w", vault.ErrUnreachable, requestErr)
		}
	}
	if m.containers.hasArrived() {
		return nil
	}
	return err
}

// moveProject moves the picked secrets of one project that can still move.
func (m *mover) moveProject(ctx context.Context, id vault.ProjectID, picked []string) error {
	if m.updating() {
		return vault.ErrUpdating
	}
	meta, err := m.projects.Get(ctx, id)
	if err == nil {
		err = m.projects.MoveSecrets(ctx, id, func(readable []project.Secret) ([]string, error) {
			return m.protect(coreaudit.WithProject(ctx, string(id)), meta, picked, readable)
		})
	}
	// A project deleted meanwhile has nothing left to move.
	if err != nil && !errors.Is(err, project.ErrNotFound) {
		return err
	}
	return m.state.Update(func(state *vault.State) { delete(state.Pending, id) })
}

// protect stores the picked secrets in the vault and returns the keys of
// those it did. A key is returned only after its value was read back.
func (m *mover) protect(ctx context.Context, meta project.Meta, picked []string, readable []project.Secret) ([]string, error) {
	var keys []string
	for _, next := range m.pick(meta, readable) {
		key := next.secret.Key
		if !slices.Contains(picked, key) {
			continue
		}
		next.secret.UpdatedAt = m.now().Unix()
		_, err := m.repo.Update(ctx, meta.ID, func(current map[string]vault.Secret) (vault.Secret, string, error) {
			if next.conflicts(current) {
				return vault.Secret{}, "", vault.ErrVariableTaken
			}
			return next.secret, next.value, nil
		})
		if errors.Is(err, vault.ErrVariableTaken) {
			log.Printf("vault: %s of project %s stays readable, because a protected secret uses its variables", key, meta.ID)
			continue
		}
		if err == nil {
			var stored string
			if _, stored, err = m.repo.Reveal(ctx, meta.ID, key); err == nil && stored != next.value {
				err = vault.ErrUnreadable
			}
		}
		m.record(ctx, coreaudit.ActionProjectProtectedSecretSet, meta.ID, coreaudit.Meta{"key": key, "site": next.secret.BaseURL, "moved": true}, err)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, nil
	}
	// Recorded first: a value agents saw must never miss from the notice.
	return keys, m.state.Update(func(state *vault.State) { state.Moved(meta.ID, keys) })
}
