package service

import (
	"context"
	"fmt"
	"log"
	"maps"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// secretStore owns a project's environment variables and keeps their three
// homes in sync: the durable host store, the `.env` convenience copy in the
// workspace, and the container's LXD environment. Propagation of a changed
// secret to the last two is best-effort — a failure there is logged, never
// returned, so a stored secret is never lost to a container hiccup.
//
// The last two also hold the variables of the protected secrets, so whatever
// reads a secret there finds its placeholder.
//
// Each project's changes happen one at a time, from reading the variables
// until every copy has them. Otherwise a value that just moved to the vault
// could be written back by whoever read it before, such as the process that
// replaces containers during an update.
//
// A nil SecretsRepository means secrets are unavailable; a nil
// ContainerEnvironment skips container propagation; nil ProtectedSecrets add
// nothing.
type secretStore struct {
	repo      SecretsRepository
	env       ContainerEnvironment
	lifecycle ContainerLifecycle
	protected ProtectedSecrets
}

// newSecretStore connects secret persistence to the project's container.
func newSecretStore(repo SecretsRepository, containers ContainerDependencies) *secretStore {
	return &secretStore{repo: repo, env: containers.Environment, lifecycle: containers.Lifecycle}
}

// list reads the current entries for one project.
func (s *secretStore) list(ctx context.Context, id project.ID) ([]project.Secret, error) {
	if s.repo == nil {
		return nil, nil
	}
	return s.repo.List(ctx, id)
}

// set persists the secret and refreshes the workspace and container copies.
// It is project.ErrSecretProtected when a protected secret uses the name.
func (s *secretStore) set(ctx context.Context, m project.Meta, key, value string) (project.Secret, error) {
	if s.repo == nil {
		return project.Secret{}, project.ErrSecretsUnavailable
	}
	unlock, err := s.lockChanges(ctx, m.ID)
	if err != nil {
		return project.Secret{}, err
	}
	defer unlock()
	if s.protected != nil {
		protected, err := s.protected.Protects(ctx, m.ID, key)
		if err != nil {
			// A damaged vault must not take the plain secrets with it.
			log.Printf("projects: ask whether %s of %s is protected: %v", key, m.ID, err)
		}
		if protected {
			return project.Secret{}, project.ErrSecretProtected
		}
	}
	saved, err := s.repo.Set(ctx, m.ID, key, value)
	if err != nil {
		return project.Secret{}, err
	}
	s.copyChange(ctx, m, key)
	return saved, nil
}

// delete removes the stored entry and propagates the removal where applicable.
func (s *secretStore) delete(ctx context.Context, m project.Meta, key string) error {
	if s.repo == nil {
		return project.ErrSecretsUnavailable
	}
	unlock, err := s.lockChanges(ctx, m.ID)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.repo.Delete(ctx, m.ID, key); err != nil {
		return err
	}
	s.copyChange(ctx, m, key)
	return nil
}

// deleteAll removes every stored entry for the project.
func (s *secretStore) deleteAll(ctx context.Context, id project.ID) error {
	if s.repo == nil {
		return nil
	}
	unlock, err := s.lockChanges(context.WithoutCancel(ctx), id)
	if err != nil {
		return err
	}
	defer unlock()
	return s.repo.DeleteAll(ctx, id)
}

// lockChanges makes other changes of the project's variables wait until the
// returned function is called.
func (s *secretStore) lockChanges(ctx context.Context, id project.ID) (func(), error) {
	if s.repo == nil {
		return func() {}, nil
	}
	return s.repo.LockChanges(ctx, id)
}

// fill gives a new container every variable of the project. The plain ones
// also reach it when the protected ones cannot be read. What does not reach it
// now does so later.
func (s *secretStore) fill(ctx context.Context, m project.Meta) (err error) {
	defer func() {
		if err != nil {
			s.postpone(m.ID)
		}
	}()
	unlock, err := s.lockChanges(ctx, m.ID)
	if err != nil {
		return err
	}
	defer unlock()
	environment, protectedErr, err := s.environment(ctx, m.ID)
	if err != nil {
		return err
	}
	if protectedErr != nil {
		log.Printf("projects: %s starts without its protected secrets: %v", m.ContainerName, protectedErr)
	}
	return s.applyAll(ctx, m, environment, nil)
}

// postpone has the vault service refresh the project later.
func (s *secretStore) postpone(id project.ID) {
	if s.protected != nil {
		s.protected.Postpone(id)
	}
}

// refresh writes every variable to the .env file and the container, and
// removes the stale ones there.
func (s *secretStore) refresh(ctx context.Context, m project.Meta, stale []string) error {
	unlock, err := s.lockChanges(ctx, m.ID)
	if err != nil {
		return err
	}
	defer unlock()
	return s.refreshLocked(ctx, m, stale)
}

// move hands the plain secrets to protect, which stores some of them in the
// vault and returns their keys, and then removes every readable copy of
// those. Their placeholders take the place of the values first, so an error
// leaves nothing without a variable.
func (s *secretStore) move(ctx context.Context, m project.Meta, protect func([]project.Secret) ([]string, error)) error {
	unlock, err := s.lockChanges(ctx, m.ID)
	if err != nil {
		return err
	}
	defer unlock()
	readable, err := s.list(ctx, m.ID)
	if err != nil {
		return err
	}
	keys, err := protect(readable)
	if err != nil || len(keys) == 0 {
		return err
	}
	if err := s.refreshLocked(ctx, m, nil); err != nil {
		s.postpone(m.ID)
		return err
	}
	for _, key := range keys {
		if err := s.repo.Delete(ctx, m.ID, key); err != nil {
			return err
		}
	}
	return nil
}

// refreshLocked is refresh while the project's lock is held.
func (s *secretStore) refreshLocked(ctx context.Context, m project.Meta, stale []string) error {
	environment, protectedErr, err := s.environment(ctx, m.ID)
	if err == nil {
		err = protectedErr
	}
	if err != nil {
		return err
	}
	if err := s.writeEnvFile(m, environment); err != nil {
		return err
	}
	if s.lifecycle != nil {
		// A container that is created later gets them then.
		state, err := s.lifecycle.State(ctx, m.ContainerName)
		if err != nil || state == project.ContainerStateMissing {
			return err
		}
	}
	return s.applyAll(ctx, m, environment, stale)
}

// copyChange brings the change of one stored secret to the .env file and the
// container.
func (s *secretStore) copyChange(ctx context.Context, m project.Meta, key string) {
	environment, protectedErr, err := s.environment(ctx, m.ID)
	if err != nil {
		log.Printf("projects: copy the change of %s to %s: %v", key, m.ID, err)
		return
	}
	if protectedErr != nil {
		log.Printf("projects: .env of %s is without its protected secrets: %v", m.ID, protectedErr)
	}
	if err := s.writeEnvFile(m, environment); err != nil {
		log.Printf("projects: sync .env for %s after a change of %s: %v", m.ID, key, err)
	}
	if s.env == nil || m.ContainerName == "" {
		return
	}
	// After a deletion a protected secret may still use the name.
	var set map[string]string
	var unset []string
	if value, current := environment[key]; current {
		set = map[string]string{key: value}
	} else {
		unset = []string{key}
	}
	if err := s.env.ApplyDiff(ctx, m.ContainerName, set, unset); err != nil {
		log.Printf("projects: update %s in %s: %v", key, m.ContainerName, err)
	}
}

// environment returns every variable the project's container should have. A
// protected secret goes before a plain one of the same name. When only the
// protected ones cannot be read, the plain ones are returned with protectedErr.
func (s *secretStore) environment(ctx context.Context, id project.ID) (environment map[string]string, protectedErr, err error) {
	environment, err = s.plain(ctx, id)
	if err != nil || s.protected == nil {
		return environment, nil, err
	}
	protected, err := s.protected.Environment(ctx, id)
	if err != nil {
		return environment, fmt.Errorf("list protected secrets: %w", err), nil
	}
	maps.Copy(environment, protected)
	return environment, nil, nil
}

// setupEnvironment returns every variable for the setup script. Without the
// vault it still gets the plain ones.
func (s *secretStore) setupEnvironment(ctx context.Context, id project.ID) (map[string]string, error) {
	environment, protectedErr, err := s.environment(ctx, id)
	if protectedErr != nil {
		log.Printf("projects: setup of %s runs without its protected secrets: %v", id, protectedErr)
	}
	return environment, err
}

// protectedEnvironment returns the variables of the protected secrets, or
// none when they cannot be read.
func (s *secretStore) protectedEnvironment(ctx context.Context, id project.ID) map[string]string {
	if s.protected == nil {
		return nil
	}
	protected, err := s.protected.Environment(ctx, id)
	if err != nil {
		log.Printf("projects: an agent of %s runs without its protected secrets: %v", id, err)
	}
	return protected
}

// guide returns what agents are told about the protected secrets, or nothing
// when they cannot be read.
func (s *secretStore) guide(ctx context.Context, id project.ID) string {
	if s.protected == nil {
		return ""
	}
	guide, err := s.protected.Guide(ctx, id)
	if err != nil {
		log.Printf("projects: an agent of %s is not told about its protected secrets: %v", id, err)
	}
	return guide
}

// plain returns the stored secrets as variables.
func (s *secretStore) plain(ctx context.Context, id project.ID) (map[string]string, error) {
	secrets, err := s.list(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}
	environment := make(map[string]string, len(secrets))
	for _, secret := range secrets {
		environment[secret.Key] = secret.Value
	}
	return environment, nil
}

// applyAll pushes environment into the container's LXD environment.* config
// and removes the stale names that are not in it.
func (s *secretStore) applyAll(ctx context.Context, m project.Meta, environment map[string]string, stale []string) error {
	stale = slices.DeleteFunc(slices.Clone(stale), func(name string) bool {
		_, current := environment[name]
		return current
	})
	if s.env == nil || m.ContainerName == "" || len(environment)+len(stale) == 0 {
		return nil
	}
	return s.env.ApplyDiff(ctx, m.ContainerName, environment, stale)
}

// writeEnvFile mirrors environment into the project's workspace.
func (s *secretStore) writeEnvFile(m project.Meta, environment map[string]string) error {
	if m.Cwd == "" || s.repo == nil {
		return nil
	}
	variables := make([]project.Secret, 0, len(environment))
	for _, name := range slices.Sorted(maps.Keys(environment)) {
		variables = append(variables, project.Secret{Key: name, Value: environment[name]})
	}
	return s.repo.WriteWorkspaceEnv(m.Cwd, variables)
}
