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
	signer     signer
	containers *containers
	address    func(token, key string) string
	record     func(ctx context.Context, action string, id vault.ProjectID, meta coreaudit.Meta, err error)
	now        func() time.Time
}

// run picks the secrets to move the first time, and moves those that are
// still where agents can read them. An error means that some are left; they
// work as before. So do those of a project that is not running: they wait
// without one.
func (m *mover) run(ctx context.Context) error {
	state, err := m.state.Load()
	if err != nil || state.Planned && len(state.Pending) == 0 {
		return err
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
	keyID, err := m.key(ctx, state.Server.KeyID, projects)
	if err != nil {
		return err
	}
	var failed []error
	for id, keys := range pending {
		if err := m.moveProject(ctx, id, keys, keyID); err != nil {
			failed = append(failed, fmt.Errorf("project %s: %w", id, err))
		}
	}
	return errors.Join(failed...)
}

// key returns the name of the encryption key the secrets move under, or makes
// the first one. It must be the known one and open every value there is: what
// moved under another would be lost when the right key is put back.
func (m *mover) key(ctx context.Context, known string, projects []project.Meta) (string, error) {
	current, err := m.signer.keyID(known == "")
	if err != nil {
		return "", fmt.Errorf("vault key: %w", err)
	}
	if known == "" {
		if err := m.state.Update(func(state *vault.State) { state.Server.KeyID = current }); err != nil {
			return "", err
		}
	} else if current != known {
		return "", vault.ErrOtherKey
	}
	for _, meta := range projects {
		// A damaged file says nothing about the key.
		secrets, _ := m.repo.List(ctx, meta.ID)
		for _, secret := range secrets {
			if _, _, err := m.repo.Reveal(ctx, meta.ID, secret.Key); errors.Is(err, vault.ErrUnreadable) {
				return "", fmt.Errorf("%s of project %s: %w", secret.Key, meta.ID, vault.ErrOtherKey)
			}
		}
	}
	return current, nil
}

// checkKey makes sure that the encryption key is still the one named keyID.
func (m *mover) checkKey(keyID string) error {
	current, err := m.signer.keyID(false)
	if err != nil {
		return fmt.Errorf("vault key: %w", err)
	}
	if current != keyID {
		return vault.ErrOtherKey
	}
	return nil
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

// moveProject moves the picked secrets of one project that can still move.
func (m *mover) moveProject(ctx context.Context, id vault.ProjectID, picked []string, keyID string) error {
	meta, err := m.projects.Get(ctx, id)
	if err == nil {
		if meta.Status != project.StatusRunning && !m.containers.hasArrived(id) {
			return nil
		}
		// Behind some networks a container's requests arrive from a public
		// address and are refused. Nothing may depend on the gateway there.
		if err := m.checkReachable(ctx, id); err != nil {
			return err
		}
		err = m.projects.MoveSecrets(ctx, id, func(readable []project.Secret) ([]string, error) {
			if err := m.checkKey(keyID); err != nil {
				return nil, err
			}
			keys, err := m.protect(coreaudit.WithProject(ctx, string(id)), meta, picked, readable)
			if err == nil {
				// The readable copies go next.
				err = m.checkKey(keyID)
			}
			return keys, err
		})
	}
	// A project deleted meanwhile has nothing left to move.
	if err != nil && !errors.Is(err, project.ErrNotFound) {
		return err
	}
	return m.state.Update(func(state *vault.State) { delete(state.Pending, id) })
}

// checkReachable makes sure that the requests of the project's container
// arrive here as such, by having it send one that names no secret. Only its
// arrival counts: what the container reports may be made up. An agent can send
// it another way, but then only its own project is affected.
func (m *mover) checkReachable(ctx context.Context, id vault.ProjectID) error {
	if m.containers.hasArrived(id) {
		return nil
	}
	token, err := m.signer.lasting(id)
	if err != nil {
		return err
	}
	err = m.projects.RequestFromContainer(ctx, id, m.address(token, ""))
	if m.containers.hasArrived(id) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %w", vault.ErrUnreachable, err)
	}
	return vault.ErrUnreachable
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
