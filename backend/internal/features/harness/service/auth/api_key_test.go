package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

type apiKeyTestStore struct {
	keys map[service.ProviderID]string
	err  error
}

type rejectingStoredKeyValidator struct{}

func (rejectingStoredKeyValidator) ValidateAPIKey(context.Context, string) error {
	return nil
}

func (rejectingStoredKeyValidator) ValidateAPIKeyFormat(key string) error {
	if key == "legacy-key" {
		return ErrAPIKeyRejected
	}
	return nil
}

func (s *apiKeyTestStore) HarnessAPIKey(_ context.Context, id service.ProviderID) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	return s.keys[id], nil
}

func (s *apiKeyTestStore) SaveHarnessAPIKey(_ context.Context, id service.ProviderID, key string) error {
	if s.err != nil {
		return s.err
	}
	s.keys[id] = key
	return nil
}

func (s *apiKeyTestStore) DeleteHarnessAPIKey(_ context.Context, id service.ProviderID) error {
	if s.err != nil {
		return s.err
	}
	delete(s.keys, id)
	return nil
}

func TestAPIKeyServiceLoadsMutatesAndPublishesOnlyStatus(t *testing.T) {
	store := &apiKeyTestStore{keys: map[service.ProviderID]string{service.ProviderMiniMax: "stored-key"}}
	svc, err := NewAPIKeyService(context.Background(), service.ProviderMiniMax, store, nil, allowAccountUse{})
	if err != nil {
		t.Fatal(err)
	}
	if key, ok := svc.APIKey(); !ok || key != "stored-key" || !svc.Status().Authenticated {
		t.Fatalf("initial service = (%q, %t, %#v)", key, ok, svc.Status())
	}

	updates, unsubscribe := svc.Subscribe()
	defer unsubscribe()
	if status := <-updates; !status.Authenticated {
		t.Fatalf("initial status = %#v", status)
	}
	if err := svc.Set(context.Background(), " replacement-key "); err != nil {
		t.Fatal(err)
	}
	if status := <-updates; !status.Authenticated {
		t.Fatalf("replacement status = %#v", status)
	}
	if key, _ := svc.APIKey(); key != "replacement-key" {
		t.Fatalf("key = %q", key)
	}
	if err := svc.Delete(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status := <-updates; status.Authenticated {
		t.Fatalf("delete status = %#v", status)
	}
	if _, ok := svc.APIKey(); ok {
		t.Fatal("deleted key remains available")
	}
}

func TestAPIKeyServiceDoesNotActivateAStoredUnsupportedCredentialClass(t *testing.T) {
	store := &apiKeyTestStore{keys: map[service.ProviderID]string{
		service.ProviderMiniMax: "legacy-key",
	}}
	svc, err := NewAPIKeyService(
		context.Background(),
		service.ProviderMiniMax,
		store,
		rejectingStoredKeyValidator{},
		allowAccountUse{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Authenticated() {
		t.Fatal("unsupported stored credential was activated")
	}
	if _, ok := svc.APIKey(); ok {
		t.Fatal("unsupported stored credential remains available to runs")
	}
	if got := store.keys[service.ProviderMiniMax]; got != "legacy-key" {
		t.Fatalf("stored credential was unexpectedly mutated: %q", got)
	}
}

func TestAPIKeyServiceMigratesAndSelectsNamedAccounts(t *testing.T) {
	ctx := context.Background()
	legacy := &apiKeyTestStore{keys: map[service.ProviderID]string{service.ProviderMiniMax: "legacy-key"}}
	accounts := &fakeAccountStore{sets: map[service.ProviderID]AccountSet{service.ProviderMiniMax: {}}}
	svc, err := NewAPIKeyService(ctx, service.ProviderMiniMax, legacy, nil, allowAccountUse{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.EnableAccounts(ctx, NewAccountVault(accounts, allowAccountUse{}), "MiniMax"); err != nil {
		t.Fatal(err)
	}
	snapshot := svc.AccountsSnapshot()
	if len(snapshot.Items) != 1 || snapshot.Items[0].Label != "Default" || !snapshot.Items[0].Active {
		t.Fatalf("migrated accounts = %#v", snapshot)
	}
	defaultID := snapshot.ActiveAccountID
	if key, ok := svc.APIKeyFor(defaultID); !ok || key != "legacy-key" {
		t.Fatalf("migrated key = (%q, %t)", key, ok)
	}
	if _, remains := legacy.keys[service.ProviderMiniMax]; remains {
		t.Fatal("legacy key remains after successful migration")
	}
	binding := NewAPIKeyBinding(service.ProviderMiniMax, svc)
	if !binding.AccountsAvailable() || binding.Snapshot().Accounts == nil {
		t.Fatalf("named API-key accounts were not attached to the auth binding: %#v", binding.Snapshot())
	}

	if err := svc.SetAccount(ctx, "Work", "", "work-key"); err != nil {
		t.Fatal(err)
	}
	snapshot = svc.AccountsSnapshot()
	if len(snapshot.Items) != 2 || snapshot.ActiveAccountID == defaultID {
		t.Fatalf("named accounts after add = %#v", snapshot)
	}
	workID := snapshot.ActiveAccountID
	if key, ok := svc.APIKeyFor(workID); !ok || key != "work-key" {
		t.Fatalf("work key = (%q, %t)", key, ok)
	}
	if err := svc.ActivateAccount(ctx, defaultID); err != nil {
		t.Fatal(err)
	}
	if key, ok := svc.APIKey(); !ok || key != "legacy-key" {
		t.Fatalf("active key after switch = (%q, %t)", key, ok)
	}
	if err := svc.Set(ctx, "rotated-key"); err != nil {
		t.Fatal(err)
	}
	if key, ok := svc.APIKey(); !ok || key != "rotated-key" {
		t.Fatalf("active key after compatible replace = (%q, %t)", key, ok)
	}
	if got := svc.AccountsSnapshot().Items[0].Label; got != "Default" {
		t.Fatalf("compatible replace renamed active account to %q", got)
	}
	if err := svc.DeleteAccount(ctx, workID); err != nil {
		t.Fatal(err)
	}
	if len(svc.AccountsSnapshot().Items) != 1 {
		t.Fatalf("accounts after delete = %#v", svc.AccountsSnapshot())
	}
}

func TestAPIKeyServiceRejectsBlankAndUnavailableStorage(t *testing.T) {
	svc, err := NewAPIKeyService(context.Background(), service.ProviderMiniMax, nil, nil, allowAccountUse{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Set(context.Background(), "  "); !errors.Is(err, ErrAPIKeyRequired) {
		t.Fatalf("blank key error = %v", err)
	}
	if err := svc.Set(context.Background(), "key"); !errors.Is(err, ErrAPIKeyStoreUnavailable) {
		t.Fatalf("unavailable store error = %v", err)
	}
	if err := svc.Delete(context.Background()); !errors.Is(err, ErrAPIKeyStoreUnavailable) {
		t.Fatalf("unavailable delete error = %v", err)
	}
}

func TestAPIKeyServiceValidatesBeforeReplacingStoredKey(t *testing.T) {
	store := &apiKeyTestStore{keys: map[service.ProviderID]string{
		service.ProviderMiniMax: "working-key",
	}}
	validationErr := ErrAPIKeyRejected
	validatedKey := ""
	svc, err := NewAPIKeyService(
		context.Background(),
		service.ProviderMiniMax,
		store,
		APIKeyValidatorFunc(func(_ context.Context, key string) error {
			validatedKey = key
			return validationErr
		}),
		allowAccountUse{},
	)
	if err != nil {
		t.Fatal(err)
	}

	updates, unsubscribe := svc.Subscribe()
	defer unsubscribe()
	<-updates
	if err := svc.Set(context.Background(), " rejected-key "); !errors.Is(err, ErrAPIKeyRejected) {
		t.Fatalf("Set error = %v, want ErrAPIKeyRejected", err)
	}
	if validatedKey != "rejected-key" {
		t.Fatalf("validated key = %q", validatedKey)
	}
	if key, _ := svc.APIKey(); key != "working-key" {
		t.Fatalf("active key changed after rejection: %q", key)
	}
	if key := store.keys[service.ProviderMiniMax]; key != "working-key" {
		t.Fatalf("stored key changed after rejection: %q", key)
	}
	select {
	case status := <-updates:
		t.Fatalf("rejected key published status %#v", status)
	default:
	}

	validationErr = nil
	if err := svc.Set(context.Background(), "replacement-key"); err != nil {
		t.Fatal(err)
	}
	if key, _ := svc.APIKey(); key != "replacement-key" {
		t.Fatalf("active key = %q", key)
	}
	if status := <-updates; !status.Authenticated {
		t.Fatalf("replacement status = %#v", status)
	}
}

func TestNewAPIKeyServiceReturnsStorageErrors(t *testing.T) {
	want := errors.New("read failed")
	_, err := NewAPIKeyService(context.Background(), service.ProviderMiniMax, &apiKeyTestStore{
		keys: map[service.ProviderID]string{},
		err:  want,
	}, nil, allowAccountUse{})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}
