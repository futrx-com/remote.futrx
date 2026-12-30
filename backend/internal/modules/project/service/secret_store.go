package service

import (
	"context"
	"fmt"
	"log"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// secretStore owns a project's environment variables and keeps their three
// homes in sync: the durable host store, the `.env` convenience copy in the
// workspace, and the container's LXD environment. Propagation to the last two
// is best-effort — a failure there is logged, never returned, so a stored
// secret is never lost to a container hiccup.
//
// A nil SecretsRepository means secrets are unavailable; a nil
// ContainerEnvironment skips container propagation.
type secretStore struct {
	repo SecretsRepository
	env  ContainerEnvironment
}

// delegatedSecrets keeps the grant identity outside the editable value.
type delegatedSecrets interface {
	DeleteDelegated(project.ID, string) error
	SetDelegated(context.Context, project.ID, string, string, string) (project.Secret, error)
	DelegatedOwner(project.ID, string, string) string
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
	return s.setDelegated(ctx, m, key, value, "")
}

// setDelegated publishes the credential through normal project secret sync.
func (s *secretStore) setDelegated(ctx context.Context, m project.Meta, key, value, owner string) (project.Secret, error) {
	var saved project.Secret
	var err error
	if owner == "" {
		saved, err = s.repo.Set(ctx, m.ID, key, value)
	} else if repo, ok := s.repo.(delegatedSecrets); ok {
		saved, err = repo.SetDelegated(ctx, m.ID, key, value, owner)
	} else {
		return project.Secret{}, project.ErrSecretsUnavailable
	}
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
func (s *secretStore) delete(ctx context.Context, m project.Meta, key string, delegated bool) error {
	if s.repo == nil {
		return project.ErrSecretsUnavailable
	}
	var err error
	if delegated {
		repo, ok := s.repo.(delegatedSecrets)
		if !ok {
			return project.ErrSecretsUnavailable
		}
		err = repo.DeleteDelegated(m.ID, key)
	} else {
		err = s.repo.Delete(ctx, m.ID, key)
	}
	if err != nil {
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

// syncContainer pushes every stored secret for the project into the
// container's LXD environment.* config.
func (s *secretStore) syncContainer(ctx context.Context, id project.ID, containerName string) error {
	if s.env == nil || containerName == "" {
		return nil
	}
	if s.repo == nil {
		return nil
	}
	secs, err := s.repo.List(ctx, id)
	if err != nil {
		return err
	}
	if len(secs) == 0 {
		return nil
	}
	set := make(map[string]string, len(secs))
	for _, sec := range secs {
		set[sec.Key] = sec.Value
	}
	return s.env.ApplyDiff(ctx, containerName, set, nil)
}

// syncEnvFile mirrors the project's stored secrets into its workspace.
func (s *secretStore) syncEnvFile(ctx context.Context, id project.ID, cwd string) error {
	if cwd == "" || s.repo == nil {
		return nil
	}
	secrets, err := s.repo.List(ctx, id)
	if err != nil {
		return fmt.Errorf("list secrets: %w", err)
	}
	return s.repo.WriteWorkspaceEnv(cwd, secrets)
}
