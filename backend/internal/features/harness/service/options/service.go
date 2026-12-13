// Package options keeps the values users choose for a harness's options and
// resolves them for a run. It is the platform side of the adapter's
// Manifest.Options: the adapter declares the controls, this package stores
// and merges the choices, and the runner hands the result to the adapter.
package options

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// Service stores option values at three levels (a user's defaults, a
// project's, and a chat's) and resolves them for a run, a narrower level
// overriding a wider one. Secret options never reach the plain store: their
// values go to the SecretStore, and a run gets only the variables that will
// hold them.
type Service struct {
	values  Repository
	secrets SecretStore
}

// Repository stores plain option values per Key. It never holds a secret.
type Repository interface {
	Values(ctx context.Context, key Key) (adapter.OptionValues, error)
	SaveValues(ctx context.Context, key Key, values adapter.OptionValues) error
}

// SecretStore keeps secret option values per Key and option ID.
type SecretStore interface {
	Secret(ctx context.Context, key Key, optionID string) (string, bool, error)
	SetSecret(ctx context.Context, key Key, optionID, value string) error
	DeleteSecret(ctx context.Context, key Key, optionID string) error
}

// Key names one set of values: a harness's options at one level, owned by a
// user, project, or chat ID.
type Key struct {
	Harness service.ProviderID
	Level   Level
	Owner   string
}

// Level names where values are set, such as LevelProject.
type Level string

// Scope is where a run's values come from: the user's defaults, then the
// project's, then the chat's. An empty ID skips its level.
type Scope struct {
	UserID    string
	ProjectID string
	ChatID    string
}

// New returns a Service storing plain values in values and secrets in
// secrets.
func New(values Repository, secrets SecretStore) *Service {
	return &Service{values: values, secrets: secrets}
}

// Set replaces the plain values at key after checking them against
// manifest. It returns ErrSecretInValues for a secret option, and
// adapter.ErrInvalidOption for unknown options or bad values.
func (s *Service) Set(ctx context.Context, manifest adapter.Manifest, key Key, values adapter.OptionValues) error {
	for _, declared := range manifest.Options {
		if _, ok := values[declared.ID]; ok && declared.Type == adapter.OptionSecret {
			return fmt.Errorf("%w: %s", ErrSecretInValues, declared.ID)
		}
	}
	if _, err := manifest.Options.Resolve(values); err != nil {
		return err
	}
	return s.values.SaveValues(ctx, key, values)
}

// SetSecret stores value for the secret option optionID at key, or removes
// it when value is empty. It returns ErrNotSecret for an option that is not
// a declared secret.
func (s *Service) SetSecret(ctx context.Context, manifest adapter.Manifest, key Key, optionID, value string) error {
	if !isSecret(manifest, optionID) {
		return fmt.Errorf("%w: %s", ErrNotSecret, optionID)
	}
	if value == "" {
		return s.secrets.DeleteSecret(ctx, key, optionID)
	}
	return s.secrets.SetSecret(ctx, key, optionID, value)
}

// Resolve merges the values of scope for harness, user then project then
// chat, marks each secret stored at any level as set, and resolves the
// result against manifest, filling defaults.
func (s *Service) Resolve(ctx context.Context, manifest adapter.Manifest, scope Scope) (adapter.Options, error) {
	merged := adapter.OptionValues{}
	keys := scope.keys(manifest.ID)
	for _, key := range keys {
		values, err := s.values.Values(ctx, key)
		if err != nil {
			return adapter.Options{}, err
		}
		maps.Copy(merged, values)
	}
	secrets, err := s.secretValues(ctx, manifest, keys)
	if err != nil {
		return adapter.Options{}, err
	}
	for optionID := range secrets {
		merged[optionID] = json.RawMessage(`true`)
	}
	return manifest.Options.Resolve(merged)
}

// SecretEnvironment returns the variables to set for a run in scope: each
// stored secret option's EnvVar and its value, the narrowest level winning.
func (s *Service) SecretEnvironment(ctx context.Context, manifest adapter.Manifest, scope Scope) (map[string]string, error) {
	secrets, err := s.secretValues(ctx, manifest, scope.keys(manifest.ID))
	if err != nil {
		return nil, err
	}
	environment := make(map[string]string, len(secrets))
	for _, declared := range manifest.Options {
		if value, ok := secrets[declared.ID]; ok {
			environment[declared.EnvVar] = value
		}
	}
	return environment, nil
}

// secretValues returns the stored value of each secret option across keys,
// a later key overriding an earlier one.
func (s *Service) secretValues(ctx context.Context, manifest adapter.Manifest, keys []Key) (map[string]string, error) {
	secrets := map[string]string{}
	for _, declared := range manifest.Options {
		if declared.Type != adapter.OptionSecret {
			continue
		}
		for _, key := range keys {
			value, ok, err := s.secrets.Secret(ctx, key, declared.ID)
			if err != nil {
				return nil, err
			}
			if ok {
				secrets[declared.ID] = value
			}
		}
	}
	return secrets, nil
}

// keys returns the keys of s for harness, widest level first.
func (s Scope) keys(harness service.ProviderID) []Key {
	var keys []Key
	for _, level := range []struct {
		level Level
		owner string
	}{{LevelUser, s.UserID}, {LevelProject, s.ProjectID}, {LevelChat, s.ChatID}} {
		if level.owner != "" {
			keys = append(keys, Key{Harness: harness, Level: level.level, Owner: level.owner})
		}
	}
	return keys
}

// isSecret reports whether manifest declares optionID as an OptionSecret.
func isSecret(manifest adapter.Manifest, optionID string) bool {
	for _, declared := range manifest.Options {
		if declared.ID == optionID {
			return declared.Type == adapter.OptionSecret
		}
	}
	return false
}
