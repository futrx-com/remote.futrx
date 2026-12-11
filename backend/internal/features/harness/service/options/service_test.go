package options

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// memory is an in-memory Repository and SecretStore.
type memory struct {
	values  map[Key]adapter.OptionValues
	secrets map[Key]map[string]string
}

// Values returns the values at key.
func (m *memory) Values(_ context.Context, key Key) (adapter.OptionValues, error) {
	return m.values[key], nil
}

// SaveValues replaces the values at key.
func (m *memory) SaveValues(_ context.Context, key Key, values adapter.OptionValues) error {
	m.values[key] = values
	return nil
}

// Secret returns a stored secret.
func (m *memory) Secret(_ context.Context, key Key, optionID string) (string, bool, error) {
	value, ok := m.secrets[key][optionID]
	return value, ok, nil
}

// SetSecret stores a secret.
func (m *memory) SetSecret(_ context.Context, key Key, optionID, value string) error {
	if m.secrets[key] == nil {
		m.secrets[key] = map[string]string{}
	}
	m.secrets[key][optionID] = value
	return nil
}

// DeleteSecret removes a secret.
func (m *memory) DeleteSecret(_ context.Context, key Key, optionID string) error {
	delete(m.secrets[key], optionID)
	return nil
}

// manifest declares a number, a prompt, and a secret token.
func manifest() adapter.Manifest {
	return adapter.Manifest{ID: "acme", Options: adapter.OptionSet{
		{ID: adapter.StandardMaxTurns, Label: "Max turns", Type: adapter.OptionNumber, Default: json.RawMessage(`10`)},
		{ID: adapter.StandardSystemPrompt, Label: "System prompt", Type: adapter.OptionText},
		{ID: "acme.token", Label: "Token", Type: adapter.OptionSecret, EnvVar: "ACME_TOKEN"},
	}}
}

// TestResolveLayersUserProjectAndChat checks that a narrower level wins, a
// default fills the gap, and a secret stored anywhere is set by variable
// only.
func TestResolveLayersUserProjectAndChat(t *testing.T) {
	store := &memory{values: map[Key]adapter.OptionValues{}, secrets: map[Key]map[string]string{}}
	service := New(store, store)
	ctx := context.Background()
	scope := Scope{UserID: "ana", ProjectID: "p1", ChatID: "c1"}
	user := Key{Harness: "acme", Level: LevelUser, Owner: "ana"}
	chat := Key{Harness: "acme", Level: LevelChat, Owner: "c1"}

	if err := service.Set(ctx, manifest(), user, adapter.OptionValues{
		adapter.StandardMaxTurns: json.RawMessage(`5`), adapter.StandardSystemPrompt: json.RawMessage(`"Be brief."`),
	}); err != nil {
		t.Fatalf("Set(user) = %v", err)
	}
	if err := service.Set(ctx, manifest(), chat, adapter.OptionValues{adapter.StandardSystemPrompt: json.RawMessage(`"Review only."`)}); err != nil {
		t.Fatalf("Set(chat) = %v", err)
	}
	if err := service.SetSecret(ctx, manifest(), user, "acme.token", "tok-123"); err != nil {
		t.Fatalf("SetSecret() = %v", err)
	}

	options, err := service.Resolve(ctx, manifest(), scope)
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	if turns, _ := options.Number(adapter.StandardMaxTurns); turns != 5 {
		t.Errorf("max turns = %v, want the user's 5", turns)
	}
	if prompt, _ := options.String(adapter.StandardSystemPrompt); prompt != "Review only." {
		t.Errorf("system prompt = %q, want the chat's", prompt)
	}
	if variable, ok := options.Secret("acme.token"); !ok || variable != "ACME_TOKEN" {
		t.Errorf("Secret() = %q, %v", variable, ok)
	}
	environment, err := service.SecretEnvironment(ctx, manifest(), scope)
	if err != nil || environment["ACME_TOKEN"] != "tok-123" || len(environment) != 1 {
		t.Fatalf("SecretEnvironment() = %v, %v", environment, err)
	}

	defaults, err := service.Resolve(ctx, manifest(), Scope{UserID: "ben"})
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

// TestSetKeepsSecretsOutOfValues checks that a secret cannot be stored as a
// plain value, SetSecret takes only secrets, and bad values are refused.
func TestSetKeepsSecretsOutOfValues(t *testing.T) {
	store := &memory{values: map[Key]adapter.OptionValues{}, secrets: map[Key]map[string]string{}}
	service := New(store, store)
	ctx := context.Background()
	key := Key{Harness: "acme", Level: LevelProject, Owner: "p1"}
	if err := service.Set(ctx, manifest(), key, adapter.OptionValues{"acme.token": json.RawMessage(`"tok"`)}); !errors.Is(err, ErrSecretInValues) {
		t.Errorf("Set(secret) = %v, want ErrSecretInValues", err)
	}
	if err := service.SetSecret(ctx, manifest(), key, adapter.StandardMaxTurns, "5"); !errors.Is(err, ErrNotSecret) {
		t.Errorf("SetSecret(number) = %v, want ErrNotSecret", err)
	}
	if err := service.Set(ctx, manifest(), key, adapter.OptionValues{adapter.StandardMaxTurns: json.RawMessage(`"many"`)}); !errors.Is(err, adapter.ErrInvalidOption) {
		t.Errorf("Set(bad number) = %v, want ErrInvalidOption", err)
	}
	if len(store.values) != 0 {
		t.Fatalf("refused values were stored: %v", store.values)
	}
	if err := service.SetSecret(ctx, manifest(), key, "acme.token", "tok"); err != nil {
		t.Fatal(err)
	}
	if err := service.SetSecret(ctx, manifest(), key, "acme.token", ""); err != nil {
		t.Fatalf("SetSecret(empty) = %v", err)
	}
	if _, ok := store.secrets[key]["acme.token"]; ok {
		t.Fatal("an empty value did not remove the secret")
	}
}
