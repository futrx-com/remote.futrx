package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/push"
	"github.com/futrx-com/remote.futrx.com/internal/modules/push/storage"
)

func storedSubscription(endpoint string, createdAt int64) push.Subscription {
	return push.Subscription{
		Endpoint:  endpoint,
		P256dh:    "p256dh-" + endpoint,
		Auth:      "auth-" + endpoint,
		CreatedAt: createdAt,
	}
}

func TestStoreRoundTripsSubscriptionsUnderAHashedFilename(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if err := store.Save(ctx, "Ops@Example.com", storedSubscription("https://push.example.com/a", 10)); err != nil {
		t.Fatal(err)
	}

	// Lookup is case-insensitive because the key is the normalized email.
	got, err := store.List(ctx, "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Endpoint != "https://push.example.com/a" {
		t.Fatalf("got %+v", got)
	}

	entries, err := os.ReadDir(filepath.Join(dir, push.SubscriptionsDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one file, got %d", len(entries))
	}
	// The filename must not disclose which accounts exist on this server.
	if name := entries[0].Name(); !strings.HasPrefix(name, "sha256-") || strings.Contains(name, "example.com") {
		t.Fatalf("filename %q leaks the account", name)
	}
	info, err := entries[0].Info()
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("subscriptions file = %v, %v; want mode 0600", info, err)
	}
}

func TestListIsEmptyForAnUnknownUser(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.List(context.Background(), "nobody@example.com")
	if err != nil {
		t.Fatalf("unknown user should not error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestSaveReplacesAKnownEndpointAndKeepsCreationOrder(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_ = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/b", 20))
	_ = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/a", 10))

	refreshed := storedSubscription("https://push.example.com/b", 20)
	refreshed.LastSentAt = 999
	if err := store.Save(ctx, "ops@example.com", refreshed); err != nil {
		t.Fatal(err)
	}

	got, _ := store.List(ctx, "ops@example.com")
	if len(got) != 2 {
		t.Fatalf("got %d subscriptions, want 2", len(got))
	}
	if got[0].Endpoint != "https://push.example.com/a" {
		t.Fatalf("subscriptions are not ordered by creation: %+v", got)
	}
	if got[1].LastSentAt != 999 {
		t.Fatal("the refreshed subscription did not replace the stored one")
	}
}

func TestDeleteRemovesTheFileOnceTheLastDeviceIsGone(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_ = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/a", 10))
	_ = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/b", 20))

	if err := store.Delete(ctx, "ops@example.com", "https://push.example.com/a"); err != nil {
		t.Fatal(err)
	}
	got, _ := store.List(ctx, "ops@example.com")
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}

	if err := store.Delete(ctx, "ops@example.com", "https://push.example.com/b"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, push.SubscriptionsDir))
	if len(entries) != 0 {
		t.Fatalf("expected the empty record to be removed, found %d files", len(entries))
	}
}

func TestDeletingAnUnknownEndpointIsNotAnError(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(context.Background(), "ops@example.com", "https://push.example.com/nope"); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteAllRemovesEveryDeviceAndIsIdempotent(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_ = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/a", 10))
	_ = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/b", 20))

	for i := 0; i < 2; i++ {
		if err := store.DeleteAll(ctx, "OPS@example.com"); err != nil {
			t.Fatalf("delete all %d: %v", i, err)
		}
	}
	if subscriptions, err := store.List(ctx, "ops@example.com"); err != nil || len(subscriptions) != 0 {
		t.Fatalf("subscriptions = %+v, %v; want empty", subscriptions, err)
	}
}

func TestARecordRequiresAnIdentity(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.List(context.Background(), "   "); !errors.Is(err, push.ErrInvalidIdentity) {
		t.Fatalf("err = %v, want ErrInvalidIdentity", err)
	}
}

func TestVAPIDKeysAreMintedOnceAndReusedThereafter(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	generate := func() (string, string, error) {
		calls++
		return "private-key", "public-key", nil
	}

	private, public, err := store.VAPIDKeys(generate)
	if err != nil || private != "private-key" || public != "public-key" {
		t.Fatalf("first call: %q %q %v", private, public, err)
	}

	// A second process start must reuse the stored pair: regenerating it
	// would silently invalidate every browser subscription.
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	private, public, err = reopened.VAPIDKeys(generate)
	if err != nil || private != "private-key" || public != "public-key" {
		t.Fatalf("second call: %q %q %v", private, public, err)
	}
	if calls != 1 {
		t.Fatalf("generate called %d times, want 1", calls)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}

	info, err := os.Stat(filepath.Join(dir, push.VAPIDKeyFile))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("vapid key file mode = %v, want 0600", mode)
	}
}

func TestVAPIDKeysSurfaceGenerationFailures(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = store.VAPIDKeys(func() (string, string, error) {
		return "", "", errors.New("no entropy")
	})
	if err == nil {
		t.Fatal("expected the generation failure to surface")
	}
}

// subscriptionsFile is where the store keeps email's devices. Existing
// installs depend on this layout, so it is part of the contract.
func subscriptionsFile(dataDir, email string) string {
	sum := sha256.Sum256([]byte(email))
	return filepath.Join(dataDir, push.SubscriptionsDir, "sha256-"+hex.EncodeToString(sum[:])+".json")
}

func TestStoreKeepsEachUserAtTheDocumentedPath(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), " Ops@Example.com ", storedSubscription("https://push.example.com/a", 10)); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(subscriptionsFile(dir, "ops@example.com"))
	if err != nil {
		t.Fatalf("subscriptions file is not at the hashed, normalized path: %v", err)
	}
	var record struct {
		Email         string              `json:"email"`
		Subscriptions []push.Subscription `json:"subscriptions"`
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if record.Email != "ops@example.com" || len(record.Subscriptions) != 1 ||
		record.Subscriptions[0].Endpoint != "https://push.example.com/a" {
		t.Fatalf("record = %+v", record)
	}
}

func TestNewFailsWhenTheSubscriptionsFolderCannotBeCreated(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(dataDir, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.New(dataDir); err == nil {
		t.Fatal("New() succeeded with DATA_DIR pointing at a file")
	}
}

func TestStoreStopsOnACancelledContext(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := store.List(ctx, "ops@example.com"); !errors.Is(err, context.Canceled) {
		t.Fatalf("List() error = %v, want context.Canceled", err)
	}
	if err := store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/a", 10)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Save() error = %v, want context.Canceled", err)
	}
	if err := store.Delete(ctx, "ops@example.com", "https://push.example.com/a"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Delete() error = %v, want context.Canceled", err)
	}
	if err := store.DeleteAll(ctx, "ops@example.com"); !errors.Is(err, context.Canceled) {
		t.Fatalf("DeleteAll() error = %v, want context.Canceled", err)
	}
	if got, _ := store.List(context.Background(), "ops@example.com"); len(got) != 0 {
		t.Fatalf("a cancelled Save stored %+v", got)
	}
}

// A corrupt file is reported, never silently replaced: overwriting it would
// lose the user's other devices.
func TestStoreReportsACorruptSubscriptionsFile(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := subscriptionsFile(dir, "ops@example.com")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := store.List(ctx, "ops@example.com"); err == nil || !strings.Contains(err.Error(), "parse push subscriptions") {
		t.Fatalf("List() error = %v, want a parse error", err)
	}
	if err := store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/a", 10)); err == nil {
		t.Fatal("Save() replaced a corrupt file")
	}
	if err := store.Delete(ctx, "ops@example.com", "https://push.example.com/a"); err == nil {
		t.Fatal("Delete() rewrote a corrupt file")
	}
	if data, _ := os.ReadFile(path); string(data) != "{not json" {
		t.Fatalf("corrupt file was rewritten to %q", data)
	}
}

func TestStoreReportsAnUnreadableOrUnremovableFile(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A folder where the user's file belongs can be neither read nor removed.
	path := subscriptionsFile(dir, "ops@example.com")
	if err := os.MkdirAll(filepath.Join(path, "occupied"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := store.List(ctx, "ops@example.com"); err == nil || !strings.Contains(err.Error(), "read push subscriptions") {
		t.Fatalf("List() error = %v, want a read error", err)
	}
	if err := store.DeleteAll(ctx, "ops@example.com"); err == nil || !strings.Contains(err.Error(), "remove push subscriptions") {
		t.Fatalf("DeleteAll() error = %v, want a remove error", err)
	}
	if err := store.DeleteAll(ctx, "  "); !errors.Is(err, push.ErrInvalidIdentity) {
		t.Fatalf("DeleteAll() without an email error = %v, want ErrInvalidIdentity", err)
	}
}

// Losing the subscriptions folder (an operator clearing it) must not stop new
// registrations: the folder is created again on the next write.
func TestSaveRecreatesARemovedSubscriptionsFolder(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, push.SubscriptionsDir)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), "ops@example.com", storedSubscription("https://push.example.com/a", 10)); err != nil {
		t.Fatalf("Save() after the folder was removed: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, push.SubscriptionsDir))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("subscriptions folder = %v, %v; want it recreated with mode 0700", info, err)
	}
}

// A write that cannot complete is reported and leaves the stored devices as
// they were, whether the folder refuses the new file or cannot be created
// again. Permissions do not bind root, so this only runs as an ordinary user,
// as CI does.
func TestSaveFailsInAReadOnlyFolderWithoutLosingDevices(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	readOnly := func(t *testing.T, dir string) {
		t.Helper()
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	}
	ctx := context.Background()

	t.Run("subscriptions folder is read-only", func(t *testing.T) {
		dir := t.TempDir()
		store, err := storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/a", 10)); err != nil {
			t.Fatal(err)
		}
		readOnly(t, filepath.Join(dir, push.SubscriptionsDir))

		err = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/b", 20))
		if err == nil || !strings.Contains(err.Error(), "save push subscriptions") {
			t.Fatalf("Save() error = %v, want a write error", err)
		}
		if got, _ := store.List(ctx, "ops@example.com"); len(got) != 1 || got[0].Endpoint != "https://push.example.com/a" {
			t.Fatalf("stored = %+v, want the original device only", got)
		}
	})

	t.Run("subscriptions folder is gone and DATA_DIR is read-only", func(t *testing.T) {
		dir := t.TempDir()
		store, err := storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(dir, push.SubscriptionsDir)); err != nil {
			t.Fatal(err)
		}
		readOnly(t, dir)

		err = store.Save(ctx, "ops@example.com", storedSubscription("https://push.example.com/a", 10))
		if err == nil || !strings.Contains(err.Error(), "create push subscriptions dir") {
			t.Fatalf("Save() error = %v, want a create error", err)
		}
	})
}

// A damaged key file is reported rather than replaced: minting a new pair
// would silently invalidate every browser subscription.
func TestVAPIDKeysRefuseADamagedKeyFile(t *testing.T) {
	for name, contents := range map[string]string{
		"not json":       "{",
		"no private key": `{"privateKey":"  ","publicKey":"public-key"}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			store, err := storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, push.VAPIDKeyFile)
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			_, _, err = store.VAPIDKeys(func() (string, string, error) {
				t.Fatal("a new key pair was minted over a damaged one")
				return "", "", nil
			})
			if err == nil {
				t.Fatal("VAPIDKeys() accepted a damaged key file")
			}
			if data, _ := os.ReadFile(path); string(data) != contents {
				t.Fatalf("damaged key file was rewritten to %q", data)
			}
		})
	}
}

func TestVAPIDKeysReportAnUnreadableKeyFile(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, push.VAPIDKeyFile), 0o700); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.VAPIDKeys(func() (string, string, error) {
		t.Fatal("a new key pair was minted over an unreadable one")
		return "", "", nil
	})
	if err == nil || !strings.Contains(err.Error(), "read vapid keys") {
		t.Fatalf("VAPIDKeys() error = %v, want a read error", err)
	}
}

// A key that cannot be saved is not handed out: the next start would mint a
// different one and every subscription made against this one would break.
func TestVAPIDKeysRefuseAKeyTheyCannotPersist(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	private, public, err := store.VAPIDKeys(func() (string, string, error) {
		return "private-key", "public-key", nil
	})
	if err == nil || !strings.Contains(err.Error(), "save vapid keys") || private != "" || public != "" {
		t.Fatalf("VAPIDKeys() = %q, %q, %v; want a write error and no key", private, public, err)
	}
}

func TestExpoRegistrationFollowsCurrentAccount(t *testing.T) {
	ctx := context.Background()
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	native := push.Subscription{Transport: push.ExpoTransport, Endpoint: "ExponentPushToken[test-device]"}
	browser := storedSubscription("https://push.example.org/browser", 1)
	if err := store.Save(ctx, "first@example.org", browser); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "first@example.org", native); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "second@example.org", native); err != nil {
		t.Fatal(err)
	}
	first, err := store.List(ctx, "first@example.org")
	if err != nil || len(first) != 1 || first[0].Endpoint != browser.Endpoint {
		t.Fatalf("first account devices: %v, %v", first, err)
	}
	second, err := store.List(ctx, "second@example.org")
	if err != nil || len(second) != 1 || second[0].Endpoint != native.Endpoint {
		t.Fatalf("second account devices: %v, %v", second, err)
	}
	if err := store.Delete(ctx, "second@example.org", native.Endpoint); err != nil {
		t.Fatal(err)
	}
	first, err = store.List(ctx, "first@example.org")
	if err != nil || len(first) != 1 || first[0].Endpoint != browser.Endpoint {
		t.Fatalf("retired account device reappeared: %v, %v", first, err)
	}
}

func TestExpoRegistrationRejectsArbitraryTargets(t *testing.T) {
	valid := push.Subscription{Transport: push.ExpoTransport, Endpoint: "ExpoPushToken[abc-123_XYZ]"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []push.Subscription{
		{Transport: push.ExpoTransport, Endpoint: "https://example.org"},
		{Transport: push.ExpoTransport, Endpoint: "ExpoPushToken[abc]suffix"},
		{Transport: push.ExpoTransport, Endpoint: "ExpoPushToken[abc]", Auth: "extra"},
		{Transport: "unknown", Endpoint: "ExpoPushToken[abc]"},
	} {
		if err := invalid.Validate(); !errors.Is(err, push.ErrInvalidEndpoint) {
			t.Fatalf("expected invalid endpoint, got %v", err)
		}
	}
}
