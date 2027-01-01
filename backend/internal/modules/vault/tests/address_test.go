package tests

import (
	"context"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// tokenIn returns the token of the gateway address in address.
func tokenIn(t *testing.T, address string) string {
	t.Helper()
	rest, ok := strings.CutPrefix(address, "https://remote.test"+vault.GatewayRoute)
	if !ok {
		t.Fatalf("%q is no gateway address", address)
	}
	token, _, _ := strings.Cut(rest, "/")
	return token
}

func from(ip string) func(*service.Request) {
	return func(r *service.Request) { r.ClientIP = ip }
}

func TestAnAddressWorksAtAnyTimeButOnlyFromItsContainer(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", newSecret())
	token := f.token(t)

	for ip, want := range map[string]error{
		container: nil, "::ffff:" + container: nil, "fd42::7": nil,
		// Another project's container, the server itself, and the internet.
		"10.10.0.8": vault.ErrInvalidAddress, "127.0.0.1": vault.ErrInvalidAddress, "203.0.113.9": vault.ErrInvalidAddress, "": vault.ErrInvalidAddress,
	} {
		response, err := f.send(token, "TOKEN", "GET", "/servers", from(ip))
		if !errors.Is(err, want) {
			t.Errorf("from %q = %v, want %v", ip, err, want)
		}
		if err == nil {
			read(t, response)
			if got := f.site.last(t).Header.Get("Authorization"); got != "Bearer "+secret {
				t.Errorf("the site got login %q", got)
			}
		}
	}
	// It is the same after a restart, and works at once.
	f.Service = f.open(t)
	if again := f.token(t); again != token {
		t.Fatal("the address changed with a restart")
	}
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); err != nil {
		t.Fatalf("after a restart = %v", err)
	}
	// And after any time.
	f.now = f.now.Add(40 * 24 * time.Hour)
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); err != nil {
		t.Fatalf("a month later = %v", err)
	}
}

func TestAForgedAddressIsRefused(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", newSecret())
	token := f.token(t)
	other := strings.Replace(token, string(projectID), "aaaaaaaaaaa2", 1)
	for name, forged := range map[string]string{
		"no token": "", "another word": "wrong", "another kind": strings.Replace(token, "project", "setup", 1),
		"another project's ID": other, "a changed end": token[:len(token)-1] + "!", "no signature": "project-" + string(projectID),
		"an empty signature": "project-" + string(projectID) + "-", "a path as ID": "project-../x-y", "nothing after the prefix": "project-",
	} {
		if _, err := f.send(forged, "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidAddress) {
			t.Errorf("%s = %v", name, err)
		}
	}
	// Without the key file nobody can compute one, this server included.
	if err := os.Remove(f.keyPath); err != nil {
		t.Fatal(err)
	}
	f.Service = f.open(t)
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrUnreadable) {
		t.Fatalf("without the key = %v", err)
	}
	if _, err := f.send(token, "TOKEN", "GET", "/servers", from("203.0.113.9")); !errors.Is(err, vault.ErrInvalidAddress) {
		t.Fatalf("without the key, from the internet = %v", err)
	}
	if variables, err := f.Environment(context.Background(), projectID); !errors.Is(err, vault.ErrUnreadable) || len(variables) != 0 {
		t.Fatalf("environment without the key = %v, %v", variables, err)
	}
}

// Nobody has to say who may use a secret: whatever runs in the project's
// container can, at any time.
func TestEverySecretIsInTheContainersEnvironment(t *testing.T) {
	f := newFixture(t)
	if variables, err := f.Environment(context.Background(), projectID); err != nil || len(variables) != 0 {
		t.Fatalf("a project without secrets has %v, %v", variables, err)
	}
	f.save(t, "TOKEN", newSecret())
	f.save(t, "WEBHOOK_KEY", secretFor("https://hooks.example.com/inbox"))
	variables := f.variables(t)
	if len(variables) != 4 {
		t.Fatalf("got %d variables, want only a placeholder and an address per secret", len(variables))
	}
	if variables["TOKEN"] != "protected-by-remote-send-requests-to-TOKEN_URL" ||
		variables["WEBHOOK_KEY"] != "protected-by-remote-send-requests-to-WEBHOOK_KEY_URL" ||
		tokenIn(t, variables["TOKEN_URL"]) != tokenIn(t, variables["WEBHOOK_KEY_URL"]) {
		t.Fatal("expected both placeholders and addresses for the same project")
	}
	for name, value := range variables {
		if strings.Contains(value, secret) {
			t.Errorf("%s has the value", name)
		}
	}
	if variables, err := f.Environment(context.Background(), otherProject); err != nil || len(variables) != 0 {
		t.Fatalf("another project has %v, %v", variables, err)
	}
}

func TestAChangedSecretRefreshesTheContainer(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", newSecret())
	f.save(t, "TOKEN", newSecret())
	f.save(t, "TOKEN", secretFor("https://api.hetzner.cloud/v1"))
	if err := f.Delete(context.Background(), projectID, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(f.directory.refreshed, "|"), "1:|1:TOKEN TOKEN_URL|1:TOKEN TOKEN_URL|1:HCLOUD_ENDPOINT TOKEN"; got != want {
		t.Fatalf("stale names = %q, want %q", got, want)
	}
	// A change that was refused leaves the container alone.
	f.directory.refreshed = nil
	if _, err := f.Save(context.Background(), projectID, "1BAD", newSecret(), member); err == nil || len(f.directory.refreshed) != 0 {
		t.Fatalf("a refused change = %v, refreshed %v", err, f.directory.refreshed)
	}
}

func TestManyRequestsLookUpTheContainerOnce(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", newSecret())
	token := f.token(t)
	for range 50 {
		if _, err := f.send(token, "TOKEN", "GET", "/servers"); err != nil {
			t.Fatal(err)
		}
	}
	if f.directory.lookups != 1 {
		t.Fatalf("%d lookups for 50 requests", f.directory.lookups)
	}
	// A restarted container has a new address. It is found soon, and the old
	// one stops working.
	f.directory.addresses = []string{"10.10.0.9"}
	f.now = f.now.Add(vault.ContainerAddressRetry)
	if _, err := f.send(token, "TOKEN", "GET", "/servers", from("10.10.0.9")); err != nil {
		t.Fatalf("from the new address = %v", err)
	}
	f.now = f.now.Add(vault.ContainerAddressTTL)
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidAddress) {
		t.Fatalf("from the old address = %v", err)
	}
}

func TestReadsAreRecordedDailyAndNameNoUser(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", newSecret())
	token := f.token(t)
	read := func() {
		for range 3 {
			if _, err := f.send(token, "TOKEN", "GET", "/servers"); err != nil {
				t.Fatal(err)
			}
		}
	}
	read()
	if got := f.audit.count(coreaudit.ActionProjectProtectedSecretUse); got != 1 {
		t.Fatalf("%d reads recorded on the first day", got)
	}
	entry := f.audit.entries[len(f.audit.entries)-1]
	if !entry.Actor.Empty() || entry.ProjectID != string(projectID) {
		t.Fatalf("entry = %+v", entry)
	}
	f.now = f.now.Add(vault.CounterWindow + time.Minute)
	read()
	if got := f.audit.count(coreaudit.ActionProjectProtectedSecretUse); got != 2 {
		t.Fatalf("%d reads recorded after the second day", got)
	}
}

func TestAPlainSecretMayNotReplaceAnAddress(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", newSecret())
	for name, want := range map[string]bool{"TOKEN": true, "TOKEN_URL": true, "OTHER": false} {
		if got, err := f.Protects(context.Background(), projectID, name); err != nil || got != want {
			t.Errorf("Protects(%s) = %v, %v", name, got, err)
		}
	}
}

func TestAnotherProcessMakesTheSameAddress(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", newSecret())
	if err := f.UpdateContainers(context.Background()); err != nil {
		t.Fatal(err)
	}
	// It knows only the data folder, as an update's own process does.
	beside, err := service.OpenBeside(f.dataDir, service.Dependencies{Projects: f.directory, Now: func() time.Time { return f.now }})
	if err != nil {
		t.Fatal(err)
	}
	environment, err := beside.Environment(context.Background(), projectID)
	if err != nil || !maps.Equal(environment, f.variables(t)) {
		t.Fatalf("environment = %v, %v", environment, err)
	}
}

func TestContainersAreUpdatedOnlyWhenTheirAddressesChange(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.directory.projects = append(f.directory.projects, project.Meta{ID: otherProject})
	restart := func(what, want string) {
		t.Helper()
		f.Service, f.directory.refreshed = f.open(t), nil
		if err := f.UpdateContainers(ctx); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got := strings.Join(f.directory.refreshed, "|"); got != want {
			t.Errorf("%s: refreshed %q, want %q", what, got, want)
		}
	}
	restart("the first start", "")
	f.save(t, "TOKEN", newSecret())
	restart("the start after the first secret", "")
	restart("another start", "")

	f.baseURL = "https://new.test"
	restart("a new address", "1:")
	restart("the start after that", "")

	// A key that is gone for a while is still the same key.
	key, err := os.ReadFile(f.keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.keyPath); err != nil {
		t.Fatal(err)
	}
	restart("no key", "")
	if err := os.WriteFile(f.keyPath, key, 0o600); err != nil {
		t.Fatal(err)
	}
	restart("the key is back", "")
	// Unless something needed it meanwhile.
	for what, change := range map[string]func(){
		"another plain secret": func() { _, _ = f.Environment(ctx, projectID) },
		"another address":      func() { f.baseURL += "/x" },
	} {
		if err := os.Remove(f.keyPath); err != nil {
			t.Fatal(err)
		}
		change()
		restart(what+" without the key", "")
		restart(what+" and still no key", "")
		if err := os.WriteFile(f.keyPath, key, 0o600); err != nil {
			t.Fatal(err)
		}
		restart("the key is back after "+what, "1:")
		restart("the start after that", "")
	}
	if err := os.Remove(f.keyPath); err != nil {
		t.Fatal(err)
	}
	f.Service, f.directory.refreshed = f.open(t), nil
	f.save(t, "TOKEN", newSecret())
	if got := strings.Join(f.directory.refreshed, "|"); got != "1:TOKEN TOKEN_URL" {
		t.Errorf("a value under a new key refreshed %q", got)
	}
	restart("the start with the new key", "1:")

	// So is what a change did not reach because the server was stopped.
	f.directory.stop = true
	func() {
		defer func() { _ = recover() }()
		f.save(t, "TOKEN", newSecret())
	}()
	f.directory.stop = false
	restart("a start after a stop in the middle of a change", "1:TOKEN TOKEN_URL")

	// What a change did not reach is updated by the next start.
	f.directory.refreshErrs[projectID] = errors.New("the container did not answer")
	if err := f.Delete(ctx, projectID, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	restart("a container that still does not answer", "")
	delete(f.directory.refreshErrs, projectID)
	restart("a container that answers again", "1:TOKEN TOKEN_URL")
	restart("the start after that", "")
}

func TestAnUpdateSettlesOnlyTheChangesItHasSeen(t *testing.T) {
	f := newFixture(t)
	f.save(t, "FIRST", newSecret())
	// While the container gets the first change, the second is announced, and
	// the server stops before its turn.
	f.directory.duringRefresh = func() {
		f.directory.duringRefresh, f.directory.stop = nil, true
		defer func() { _ = recover(); f.directory.stop = false }()
		f.save(t, "SECOND", newSecret())
	}
	f.save(t, "FIRST", newSecret())
	f.Service, f.directory.refreshed = f.open(t), nil
	for range 2 {
		if err := f.UpdateContainers(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(f.directory.refreshed, "|"); got != "1:FIRST FIRST_URL" {
		t.Fatalf("after the restart %q was refreshed", got)
	}
}
