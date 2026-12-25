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
// workspace, and the container's LXD environment. Propagation to the last two
// is best-effort — a failure there is logged, never returned, so a stored
// secret is never lost to a container hiccup.
//
// The last two also hold the variables of the protected secrets that work
// outside agent runs, so whatever reads a secret there finds its placeholder.
//
// A nil SecretsRepository means secrets are unavailable; a nil
// ContainerEnvironment skips container propagation; nil ProtectedSecrets add
// nothing.
type secretStore struct {
	repo      SecretsRepository
	env       ContainerEnvironment
	protected ProtectedSecrets
}

// newSecretStore connects secret persistence to the container environment.
func newSecretStore(repo SecretsRepository, env ContainerEnvironment) *secretStore {
	return &secretStore{repo: repo, env: env}
}

// list reads the current entries for one project.
func (s *secretStore) list(ctx context.Context, id project.ID) ([]project.Secret, error) {
	if s.repo == nil {
		return nil, nil
	}
	return s.repo.List(ctx, id)
}

// set persists the secret and refreshes the workspace and container copies.
func (s *secretStore) set(ctx context.Context, m project.Meta, key, value string) (project.Secret, error) {
	if s.repo == nil {
		return project.Secret{}, project.ErrSecretsUnavailable
	}
	saved, err := s.repo.Set(ctx, m.ID, key, value)
	if err != nil {
		return project.Secret{}, err
	}
	if syncErr := s.syncEnvFile(ctx, m.ID, m.Cwd); syncErr != nil {
		log.Printf("projects: sync .env for %s after set %s: %v", m.ID, key, syncErr)
	}
	if s.env != nil && m.ContainerName != "" {
		if envErr := s.env.ApplyDiff(
			ctx, m.ContainerName,
			map[string]string{key: value}, nil,
		); envErr != nil {
			log.Printf("projects: push env %s to %s: %v", key, m.ContainerName, envErr)
		}
	}
	return saved, nil
}

// delete removes the stored entry and propagates the removal where applicable.
func (s *secretStore) delete(ctx context.Context, m project.Meta, key string) error {
	if s.repo == nil {
		return project.ErrSecretsUnavailable
	}
	if err := s.repo.Delete(ctx, m.ID, key); err != nil {
		return err
	}
	if syncErr := s.syncEnvFile(ctx, m.ID, m.Cwd); syncErr != nil {
		log.Printf("projects: sync .env for %s after delete %s: %v", m.ID, key, syncErr)
	}
	if s.env != nil && m.ContainerName != "" {
		if envErr := s.env.ApplyDiff(
			ctx, m.ContainerName, nil, []string{key},
		); envErr != nil {
			log.Printf("projects: unset env %s on %s: %v", key, m.ContainerName, envErr)
		}
	}
	return nil
}

// deleteAll removes every stored entry for the project.
func (s *secretStore) deleteAll(ctx context.Context, id project.ID) error {
	if s.repo == nil {
		return nil
	}
	return s.repo.DeleteAll(ctx, id)
}

// forget deletes stored entries without touching their other copies.
func (s *secretStore) forget(ctx context.Context, id project.ID, keys []string) error {
	if s.repo == nil {
		return project.ErrSecretsUnavailable
	}
	for _, key := range keys {
		if err := s.repo.Delete(ctx, id, key); err != nil {
			return err
		}
	}
	return nil
}

// environment returns every variable the project's container should have. A
// protected secret goes before a plain one of the same name.
func (s *secretStore) environment(ctx context.Context, id project.ID) (map[string]string, error) {
	secrets, err := s.list(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}
	environment := make(map[string]string, len(secrets))
	for _, secret := range secrets {
		environment[secret.Key] = secret.Value
	}
	if s.protected != nil {
		protected, err := s.protected.Environment(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("list protected secrets: %w", err)
		}
		maps.Copy(environment, protected)
	}
	return environment, nil
}

// syncContainer pushes every variable of the project into the container's LXD
// environment.* config and removes the stale ones.
func (s *secretStore) syncContainer(ctx context.Context, id project.ID, containerName string, stale []string) error {
	if s.env == nil || containerName == "" {
		return nil
	}
	environment, err := s.environment(ctx, id)
	if err != nil {
		return err
	}
	if len(environment) == 0 && len(stale) == 0 {
		return nil
	}
	return s.env.ApplyDiff(ctx, containerName, environment, stale)
}

// syncEnvFile mirrors the project's variables into its workspace.
func (s *secretStore) syncEnvFile(ctx context.Context, id project.ID, cwd string) error {
	if cwd == "" || s.repo == nil {
		return nil
	}
	environment, err := s.environment(ctx, id)
	if err != nil {
		return err
	}
	variables := make([]project.Secret, 0, len(environment))
	for _, name := range slices.Sorted(maps.Keys(environment)) {
		variables = append(variables, project.Secret{Key: name, Value: environment[name]})
	}
	return s.repo.WriteWorkspaceEnv(cwd, variables)
}
