package tests

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// outside is a secret that also works outside agent runs.
func outside(rules ...string) service.Input {
	input := bearer(rules...)
	input.OutsideRuns = true
	return input
}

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

// lasting returns the token of the project's lasting address.
func (f *fixture) lasting(t *testing.T, variable string) string {
	t.Helper()
	variables, err := f.Environment(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	return tokenIn(t, variables[variable])
}

func from(ip string) func(*service.Request) {
	return func(r *service.Request) { r.ClientIP = ip }
}

func TestALastingAddressWorksWithoutARunButOnlyFromItsContainer(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", outside("* /**"))
	token := f.lasting(t, "TOKEN_URL")

	for ip, want := range map[string]error{
		container: nil, "::ffff:" + container: nil, "fd42::7": nil,
		// Another project's container, the server itself, and the internet.
		"10.10.0.8": vault.ErrInvalidGrant, "127.0.0.1": vault.ErrInvalidGrant, "203.0.113.9": vault.ErrInvalidGrant, "": vault.ErrInvalidGrant,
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
	if again := f.lasting(t, "TOKEN_URL"); again != token {
		t.Fatal("the lasting address changed with a restart")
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

func TestAForgedLastingAddressIsRefused(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", outside("* /**"))
	token := f.lasting(t, "TOKEN_URL")
	other := strings.Replace(token, string(projectID), "aaaaaaaaaaa2", 1)
	for name, forged := range map[string]string{
		"another project's ID": other, "a changed end": token[:len(token)-1] + "!", "no signature": "project-" + string(projectID),
		"an empty signature": "project-" + string(projectID) + "-", "a path as ID": "project-../x-y", "nothing after the prefix": "project-",
	} {
		if _, err := f.send(forged, "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
			t.Errorf("%s = %v", name, err)
		}
	}
	// Without the key file nobody can compute one, this server included.
	if err := os.Remove(f.keyPath); err != nil {
		t.Fatal(err)
	}
	f.Service = f.open(t)
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("without the key = %v", err)
	}
	if variables, err := f.Environment(context.Background(), projectID); !errors.Is(err, vault.ErrUnreadable) || len(variables) != 0 {
		t.Fatalf("environment without the key = %v, %v", variables, err)
	}
	// Setup still runs; the requests it makes say what is wrong.
	variables, release, err := f.GrantSetup(context.Background(), projectID)
	if err != nil {
		t.Fatalf("setup without the key = %v", err)
	}
	defer release()
	if _, err := f.send(tokenIn(t, variables["TOKEN_URL"]), "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrUnreadable) {
		t.Fatalf("a request without the key = %v", err)
	}
}

func TestASecretForRunsOnlyIsNotUsableOutsideThem(t *testing.T) {
	f := newFixture(t)
	f.save(t, "OPEN", outside("* /**"))
	f.save(t, "RUNS", bearer("* /**"))
	variables, err := f.Environment(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	if _, there := variables["RUNS"]; there || variables["RUNS_URL"] != "" || variables["OPEN"] != "protected-by-remote-send-requests-to-OPEN_URL" {
		t.Fatalf("environment = %v", variables)
	}
	// The address differs only in the name, so an agent can guess it.
	token := f.lasting(t, "OPEN_URL")
	if _, err := f.send(token, "RUNS", "GET", "/servers"); !errors.Is(err, vault.ErrOnlyInRuns) {
		t.Fatalf("at the lasting address = %v", err)
	}
	if len(f.site.requests) != 0 || f.audit.count(coreaudit.ActionProjectProtectedSecretRefuse) != 1 {
		t.Fatalf("%d requests sent, %d refusals recorded", len(f.site.requests), f.audit.count(coreaudit.ActionProjectProtectedSecretRefuse))
	}
	_, run, revoke := f.grant(t, member)
	defer revoke()
	if _, err := f.send(run, "RUNS", "GET", "/servers"); err != nil {
		t.Fatalf("in a run = %v", err)
	}
}

func TestSetupUsesEverySecretUntilItEnds(t *testing.T) {
	f := newFixture(t)
	f.save(t, "OPEN", outside("* /**"))
	f.save(t, "RUNS", bearer("FETCH /owner/repo", "GET /**"))
	variables, release, err := f.GrantSetup(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	if variables["RUNS"] == "" || variables["GIT_CONFIG_COUNT"] != "3" {
		t.Fatalf("setup got %v", variables)
	}
	for _, value := range variables {
		if strings.Contains(value, secret) {
			t.Fatal("setup got the value")
		}
	}
	// What setup writes into a file must keep working, so it gets the lasting
	// address where there is one.
	if got := tokenIn(t, variables["OPEN_URL"]); got != f.lasting(t, "OPEN_URL") {
		t.Error("setup did not get the lasting address")
	}
	temporary := tokenIn(t, variables["RUNS_URL"])
	if _, err := f.send(temporary, "RUNS", "GET", "/servers"); err != nil {
		t.Fatalf("during setup = %v", err)
	}
	if _, err := f.send(temporary, "RUNS", "GET", "/servers", from("10.10.0.8")); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("from another container = %v", err)
	}
	release()
	if _, err := f.send(temporary, "RUNS", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("after setup = %v", err)
	}
}

func TestSetupNeedsNothingWithoutProtectedSecrets(t *testing.T) {
	variables, release, err := newFixture(t).GrantSetup(context.Background(), projectID)
	if err != nil || len(variables) != 0 {
		t.Fatalf("setup = %v, %v", variables, err)
	}
	release()
}

func TestAChangedSecretRefreshesTheContainerIfItIsUsedThere(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.save(t, "RUNS", bearer("GET /**"))
	if len(f.directory.refreshed) != 0 {
		t.Fatal("a secret for runs only changed the container")
	}
	f.save(t, "TOKEN", outside("GET /**"))
	f.save(t, "TOKEN", outside("* /**"))
	renamed := outside("* /**")
	renamed.AddressVariable = "ENDPOINT"
	f.save(t, "TOKEN", renamed)
	off := renamed
	off.OutsideRuns = false
	f.save(t, "TOKEN", off)
	f.save(t, "TOKEN", renamed)
	if err := f.Delete(ctx, projectID, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(f.directory.refreshed, "|"), "1:|1:TOKEN TOKEN_URL|1:TOKEN TOKEN_URL|1:ENDPOINT TOKEN|1:|1:ENDPOINT TOKEN"; got != want {
		t.Fatalf("stale names = %q, want %q", got, want)
	}
}

func TestManyRequestsLookUpTheContainerOnce(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", outside("* /**"))
	token := f.lasting(t, "TOKEN_URL")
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
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("from the old address = %v", err)
	}
}

func TestUseOutsideRunsIsRecordedDailyAndNamesNoUser(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", outside("* /**"))
	token := f.lasting(t, "TOKEN_URL")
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
	if !entry.Actor.Empty() || entry.Meta["outsideRun"] != true || entry.ProjectID != string(projectID) {
		t.Fatalf("entry = %+v", entry)
	}
	f.now = f.now.Add(vault.ProjectWindow + time.Minute)
	read()
	if got := f.audit.count(coreaudit.ActionProjectProtectedSecretUse); got != 2 {
		t.Fatalf("%d reads recorded after the second day", got)
	}
}

func TestAPlainSecretMayNotReplaceAnAddress(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", outside("* /**"))
	for name, want := range map[string]bool{"TOKEN": true, "TOKEN_URL": true, "OTHER": false} {
		if got, err := f.Protects(context.Background(), projectID, name); err != nil || got != want {
			t.Errorf("Protects(%s) = %v, %v", name, got, err)
		}
	}
}

func TestSetupInAnotherProcessUsesTheServersGateway(t *testing.T) {
	f := newFixture(t)
	f.save(t, "OPEN", outside("* /**"))
	f.save(t, "RUNS", bearer("* /**"))
	if err := f.UpdateContainers(context.Background()); err != nil {
		t.Fatal(err)
	}
	// It knows only the data folder, as an update's own process does.
	beside, err := service.OpenBeside(f.dataDir, service.Dependencies{Projects: f.directory, Now: func() time.Time { return f.now }})
	if err != nil {
		t.Fatal(err)
	}
	variables, release, err := beside.GrantSetup(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	if got := tokenIn(t, variables["OPEN_URL"]); got != f.lasting(t, "OPEN_URL") {
		t.Error("the other process made another lasting address")
	}
	environment, err := beside.Environment(context.Background(), projectID)
	if err != nil || environment["OPEN_URL"] != variables["OPEN_URL"] {
		t.Errorf("environment = %v, %v", environment, err)
	}
	temporary := tokenIn(t, variables["RUNS_URL"])
	if _, err := f.send(temporary, "RUNS", "GET", "/servers"); err != nil {
		t.Fatalf("during setup = %v", err)
	}
	if _, err := f.send(temporary, "RUNS", "GET", "/servers", from("10.10.0.8")); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("from another container = %v", err)
	}
	release()
	// This server cannot know that it ended, but time ends it as well.
	f.now = f.now.Add(vault.SetupTTL)
	if _, err := f.send(temporary, "RUNS", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("after its time = %v", err)
	}
	f.Service = f.open(t)
	if _, err := f.send(temporary, "RUNS", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("after its time and a restart = %v", err)
	}
}

func TestAForgedSetupAddressIsRefused(t *testing.T) {
	f := newFixture(t)
	f.save(t, "RUNS", bearer("* /**"))
	variables, release, err := f.GrantSetup(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	token := tokenIn(t, variables["RUNS_URL"])
	parts := strings.SplitN(token, "-", 5)
	if len(parts) != 5 {
		t.Fatalf("%d parts", len(parts))
	}
	with := func(index int, part string) string {
		changed := append([]string(nil), parts...)
		changed[index] = part
		return strings.Join(changed, "-")
	}
	for name, forged := range map[string]string{
		"another kind": with(0, "project"), "another project": with(1, "aaaaaaaaaaa2"), "a later end": with(2, "9999999999"),
		"a sign in the end": with(2, "+"+parts[2]), "another nonce": with(3, "00"), "no signature": with(4, ""),
		"a cut signature": token[:len(token)-1], "only the kind": "setup", "no nonce": strings.Join(parts[:3], "-"),
	} {
		if _, err := f.send(forged, "RUNS", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
			t.Errorf("%s = %v", name, err)
		}
	}
	if _, err := f.send(token, "RUNS", "GET", "/servers"); err != nil {
		t.Fatalf("the real one = %v", err)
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
	f.save(t, "TOKEN", outside("* /**"))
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
	f.save(t, "TOKEN", outside("* /**"))
	if got := strings.Join(f.directory.refreshed, "|"); got != "1:TOKEN TOKEN_URL" {
		t.Errorf("a value under a new key refreshed %q", got)
	}
	restart("the start with the new key", "1:")

	// So is what a change did not reach because the server was stopped.
	f.directory.stop = true
	func() {
		defer func() { _ = recover() }()
		f.save(t, "TOKEN", outside("GET /**"))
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

func TestAnEndedRunCannotBeCountedAgain(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", bearer("* /**"))
	_, token, revoke := f.grant(t, member)
	// The run ends while its request is on the way.
	f.site.started = func(context.Context) { revoke() }
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.send(token, "TOKEN", "GET", "/servers"); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Fatalf("after the run = %v", err)
	}
}

func TestAnUpdateSettlesOnlyTheChangesItHasSeen(t *testing.T) {
	f := newFixture(t)
	f.save(t, "FIRST", outside("* /**"))
	// While the container gets the first change, the second is announced, and
	// the server stops before its turn.
	f.directory.duringRefresh = func() {
		f.directory.duringRefresh, f.directory.stop = nil, true
		defer func() { _ = recover(); f.directory.stop = false }()
		f.save(t, "SECOND", outside("* /**"))
	}
	f.save(t, "FIRST", outside("GET /**"))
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
