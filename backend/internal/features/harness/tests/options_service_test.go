package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/options"
)

// optionsMemory is an in-memory options.Repository and options.SecretStore.
type optionsMemory struct {
	values  map[options.Key]adapter.OptionValues
	secrets map[options.Key]map[string]string
}

// Values returns the values at key.
func (m *optionsMemory) Values(_ context.Context, key options.Key) (adapter.OptionValues, error) {
	return m.values[key], nil
}

// SaveValues replaces the values at key.
func (m *optionsMemory) SaveValues(_ context.Context, key options.Key, values adapter.OptionValues) error {
	m.values[key] = values
	return nil
}

// Secret returns a stored secret.
func (m *optionsMemory) Secret(_ context.Context, key options.Key, optionID string) (string, bool, error) {
	value, ok := m.secrets[key][optionID]
	return value, ok, nil
}

// SetSecret stores a secret.
func (m *optionsMemory) SetSecret(_ context.Context, key options.Key, optionID, value string) error {
	if m.secrets[key] == nil {
		m.secrets[key] = map[string]string{}
	}
	m.secrets[key][optionID] = value
	return nil
}

// DeleteSecret removes a secret.
func (m *optionsMemory) DeleteSecret(_ context.Context, key options.Key, optionID string) error {
	delete(m.secrets[key], optionID)
	return nil
}

// optionsManifest declares a number, a prompt, and a secret token.
func optionsManifest() adapter.Manifest {
	return adapter.Manifest{ID: "acme", Options: adapter.OptionSet{
		{ID: adapter.StandardMaxTurns, Label: "Max turns", Type: adapter.OptionNumber, Default: json.RawMessage(`10`)},
		{ID: adapter.StandardSystemPrompt, Label: "System prompt", Type: adapter.OptionText},
		{ID: "acme.token", Label: "Token", Type: adapter.OptionSecret, EnvVar: "ACME_TOKEN"},
	}}
}

// TestOptionsResolveLayersUserProjectAndChat checks that a narrower level wins, a
// default fills the gap, and a secret stored anywhere is set by variable
// only.
func TestOptionsResolveLayersUserProjectAndChat(t *testing.T) {
	store := &optionsMemory{values: map[options.Key]adapter.OptionValues{}, secrets: map[options.Key]map[string]string{}}
	service := options.New(store, store)
	ctx := context.Background()
	scope := options.Scope{UserID: "ana", ProjectID: "p1", ChatID: "c1"}
	user := options.Key{Harness: "acme", Level: options.LevelUser, Owner: "ana"}
	chat := options.Key{Harness: "acme", Level: options.LevelChat, Owner: "c1"}

	if err := service.Set(ctx, optionsManifest(), user, adapter.OptionValues{
		adapter.StandardMaxTurns: json.RawMessage(`5`), adapter.StandardSystemPrompt: json.RawMessage(`"Be brief."`),
	}); err != nil {
		t.Fatalf("Set(user) = %v", err)
	}
	if err := service.Set(ctx, optionsManifest(), chat, adapter.OptionValues{adapter.StandardSystemPrompt: json.RawMessage(`"Review only."`)}); err != nil {
		t.Fatalf("Set(chat) = %v", err)
	}
	if err := service.SetSecret(ctx, optionsManifest(), user, "acme.token", "tok-123"); err != nil {
		t.Fatalf("SetSecret() = %v", err)
	}

	resolved, err := service.Resolve(ctx, optionsManifest(), scope)
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if turns, _ := resolved.Number(adapter.StandardMaxTurns); turns != 5 {
		t.Errorf("max turns = %v, want the user's 5", turns)
	}
	if prompt, _ := resolved.String(adapter.StandardSystemPrompt); prompt != "Review only." {
		t.Errorf("system prompt = %q, want the chat's", prompt)
	}
	if variable, ok := resolved.Secret("acme.token"); !ok || variable != "ACME_TOKEN" {
		t.Errorf("Secret() = %q, %v", variable, ok)
	}
	environment, err := service.SecretEnvironment(ctx, optionsManifest(), scope)
	if err != nil || environment["ACME_TOKEN"] != "tok-123" || len(environment) != 1 {
		t.Fatalf("SecretEnvironment() = %v, %v", environment, err)
	}

	defaults, err := service.Resolve(ctx, optionsManifest(), options.Scope{UserID: "ben"})
	if err != nil {
		t.Fatalf("Resolve(new user) = %v", err)
	}
	if turns, _ := defaults.Number(adapter.StandardMaxTurns); turns != 10 {
		t.Errorf("max turns for a new user = %v, want the default 10", turns)
	}
	if _, ok := defaults.Secret("acme.token"); ok {
		t.Error("a user without a stored token has one")
	}
}

// TestOptionsSetKeepsSecretsOutOfValues checks that a secret cannot be stored as a
// plain value, SetSecret takes only secrets, and bad values are refused.
func TestOptionsSetKeepsSecretsOutOfValues(t *testing.T) {
	store := &optionsMemory{values: map[options.Key]adapter.OptionValues{}, secrets: map[options.Key]map[string]string{}}
	service := options.New(store, store)
	ctx := context.Background()
	key := options.Key{Harness: "acme", Level: options.LevelProject, Owner: "p1"}
	if err := service.Set(ctx, optionsManifest(), key, adapter.OptionValues{"acme.token": json.RawMessage(`"tok"`)}); !errors.Is(err, options.ErrSecretInValues) {
		t.Errorf("Set(secret) = %v, want ErrSecretInValues", err)
	}
	if err := service.SetSecret(ctx, optionsManifest(), key, adapter.StandardMaxTurns, "5"); !errors.Is(err, options.ErrNotSecret) {
		t.Errorf("SetSecret(number) = %v, want ErrNotSecret", err)
	}
	if err := service.Set(ctx, optionsManifest(), key, adapter.OptionValues{adapter.StandardMaxTurns: json.RawMessage(`"many"`)}); !errors.Is(err, adapter.ErrInvalidOption) {
		t.Errorf("Set(bad number) = %v, want ErrInvalidOption", err)
	}
	if len(store.values) != 0 {
		t.Fatalf("refused values were stored: %v", store.values)
	}
	if err := service.SetSecret(ctx, optionsManifest(), key, "acme.token", "tok"); err != nil {
		t.Fatal(err)
	}
	if err := service.SetSecret(ctx, optionsManifest(), key, "acme.token", ""); err != nil {
		t.Fatalf("SetSecret(empty) = %v", err)
	}
	if _, ok := store.secrets[key]["acme.token"]; ok {
		t.Fatal("an empty value did not remove the secret")
	}
}
