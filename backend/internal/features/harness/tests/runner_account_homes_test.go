package tests

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// runnerUserHomeAccountsAdapter is the accounts harness as a CLI that has
// no variable moving its home and finds it only in HOME (Home.ViaHOME), as
// agy does. Its login is auth.json in the home, whose token also names the
// account.
type runnerUserHomeAccountsAdapter struct {
	runnerAccountsAdapter
}

// runnerFolderLoginAdapter is the accounts harness with its login kept in
// a folder of files, state/ in the home, as Kimi does, and a setting file,
// config.toml, the login needs. state/token names the account.
type runnerFolderLoginAdapter struct {
	runnerAccountsAdapter
}

// Manifest finds the home through HOME and shares settings.json.
func (a runnerUserHomeAccountsAdapter) Manifest() adapter.Manifest {
	manifest := a.runnerAccountsAdapter.Manifest()
	manifest.Auth.Methods[0].Credentials.Files = []string{"auth.json"}
	manifest.Home = adapter.Home{Dir: ".acme", ViaHOME: true, Shared: []string{"settings.json"}}
	return manifest
}

// ReadLogin reads the token, which also names the account.
func (runnerUserHomeAccountsAdapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	var login runnerAccountLogin
	_ = json.Unmarshal(files["auth.json"], &login)
	if login.Token == "" {
		return nil, adapter.ErrNotSignedIn
	}
	login.Account = login.Token
	return json.Marshal(login)
}

// WriteLogin writes the token to auth.json.
func (runnerUserHomeAccountsAdapter) WriteLogin(_ string, _ map[string][]byte, encoded json.RawMessage) (map[string][]byte, error) {
	var login runnerAccountLogin
	if json.Unmarshal(encoded, &login) != nil || login.Token == "" {
		return nil, errors.New("not an Acme login")
	}
	data, _ := json.Marshal(map[string]string{"token": login.Token})
	return map[string][]byte{"auth.json": data}, nil
}

// Manifest keeps the login in the folder state, with config.toml as its
// setting, in a home ACME_HOME moves.
func (a runnerFolderLoginAdapter) Manifest() adapter.Manifest {
	manifest := a.runnerAccountsAdapter.Manifest()
	method := &manifest.Auth.Methods[0]
	method.Credentials.Files, method.Credentials.Directory = nil, "state"
	method.Credentials.Settings = []string{"config.toml"}
	manifest.Home = adapter.Home{Dir: ".acme", EnvVar: "ACME_HOME", Shared: []string{"skills"}}
	return manifest
}

// ReadLogin returns every file of the folder, by name.
func (runnerFolderLoginAdapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	login := map[string]string{}
	for name, data := range files {
		if strings.HasPrefix(name, "state/") {
			login[name] = string(data)
		}
	}
	if login["state/token"] == "" {
		return nil, adapter.ErrNotSignedIn
	}
	return json.Marshal(login)
}

// WriteLogin returns the folder's files, keeping every other file.
func (runnerFolderLoginAdapter) WriteLogin(_ string, files map[string][]byte, encoded json.RawMessage) (map[string][]byte, error) {
	var login map[string]string
	if json.Unmarshal(encoded, &login) != nil || login["state/token"] == "" {
		return nil, errors.New("not an Acme login")
	}
	written := map[string][]byte{}
	for name, data := range files {
		if !strings.HasPrefix(name, "state/") {
			written[name] = data
		}
	}
	for name, data := range login {
		written[name] = []byte(data)
	}
	return written, nil
}

// AccountIdentity names the account by its token.
func (runnerFolderLoginAdapter) AccountIdentity(_ string, encoded json.RawMessage) map[string]string {
	var login map[string]string
	if json.Unmarshal(encoded, &login) != nil {
		return nil
	}
	return map[string]string{"account": login["state/token"]}
}

// runnerFolderCredential returns a saved folder login of files.
func runnerFolderCredential(files map[string]string) json.RawMessage {
	data, _ := json.Marshal(files)
	return data
}

// TestRunnerSavedAccountsOfACLIFoundThroughHOME checks saved accounts of a
// CLI with no home variable: each account runs with a HOME of its own that
// holds the CLI's home with only that account's login, the default home's
// shared entries, and links to every other entry of the real user home; the
// home variable is never set; and an account login runs in a private HOME.
func TestRunnerSavedAccountsOfACLIFoundThroughHOME(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("one", "one")},
		{ID: "two", Label: "Two", Credential: runnerAccountCredential("two", "two")},
	}}
	a := runnerNewAccountsOf(t, runnerUserHomeAccountsAdapter{}, set, runnerAccountsPolicy("one", "two"))
	if err := os.MkdirAll(filepath.Join(a.home, ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{".gitconfig": "[user]\n\tname = Ana\n", ".acme/settings.json": `{"theme":"dark"}`} {
		if err := os.WriteFile(filepath.Join(a.home, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	a.run(t, "first", service.RunRequest{})
	a.run(t, "second", service.RunRequest{AccountID: "two"})

	first, _ := a.variable("first", "HOME")
	second, _ := a.variable("second", "HOME")
	accountHomes := filepath.Join(a.home, ".acme", "run-accounts") + string(filepath.Separator)
	if !strings.HasPrefix(first, accountHomes) || !strings.HasPrefix(second, accountHomes) || first == second {
		t.Fatalf("account user homes: first %q, second %q", first, second)
	}
	if _, set := a.variable("first", "ACME_HOME"); set {
		t.Fatal("a CLI found through HOME got a home variable")
	}
	if login := a.recorded("first", "auth"); !strings.Contains(login, `"token":"one"`) {
		t.Fatalf("first run's login = %s", login)
	}
	if login := a.recorded("second", "auth"); !strings.Contains(login, `"token":"two"`) {
		t.Fatalf("second run's login = %s", login)
	}
	for _, home := range []string{first, second} {
		if target, err := os.Readlink(filepath.Join(home, ".gitconfig")); err != nil || target != filepath.Join(a.home, ".gitconfig") {
			t.Fatalf("user home entry in %s = %q, %v", home, target, err)
		}
		if target, err := os.Readlink(filepath.Join(home, ".acme", "settings.json")); err != nil || target != filepath.Join(a.home, ".acme", "settings.json") {
			t.Fatalf("shared settings in %s = %q, %v", home, target, err)
		}
		if info, err := os.Lstat(filepath.Join(home, ".acme")); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Fatalf("the account's CLI home in %s = %v, %v; want its own private folder", home, info, err)
		}
	}

	if err := a.login(t, "Three", "", "three"); err != nil {
		t.Fatalf("account login: %v", err)
	}
	loginHome, _ := a.variable("login", "HOME")
	if _, set := a.variable("login", "ACME_HOME"); set || !strings.HasPrefix(loginHome, os.Getenv("TMPDIR")) {
		t.Fatalf("account login ran with HOME %q, ACME_HOME set %v", loginHome, set)
	}
	if snapshot := *a.binding.Snapshot().Accounts; len(snapshot.Items) != 3 {
		t.Fatalf("accounts = %+v", snapshot)
	}
}

// TestRunnerSavedAccountsOfALoginKeptInAFolder checks saved accounts of a
// login kept in a folder: a run's account home holds exactly the account's
// files in the folder, a file left there from before is removed, and a
// run on the host gets a copy of the host's setting file.
func TestRunnerSavedAccountsOfALoginKeptInAFolder(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerFolderCredential(map[string]string{"state/token": "one", "state/region": "global"})},
		{ID: "two", Label: "Two", Credential: runnerFolderCredential(map[string]string{"state/token": "two"})},
	}}
	a := runnerNewAccountsOf(t, runnerFolderLoginAdapter{}, set, runnerAccountsPolicy("one", "two"))
	if err := os.MkdirAll(filepath.Join(a.home, ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme", "config.toml"), []byte("model = \"k3\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a.run(t, "first", service.RunRequest{})
	home, _ := a.variable("first", "ACME_HOME")
	read := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(home, name))
		return string(data)
	}
	if read("state/token") != "one" || read("state/region") != "global" {
		t.Fatalf("account folder: token %q, region %q", read("state/token"), read("state/region"))
	}
	if info, err := os.Lstat(filepath.Join(home, "config.toml")); err != nil || !info.Mode().IsRegular() || read("config.toml") != "model = \"k3\"\n" {
		t.Fatalf("the host's setting in the account home = %v, %v, %q", info, err, read("config.toml"))
	}

	if err := os.WriteFile(filepath.Join(home, "state", "stale"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.run(t, "again", service.RunRequest{ConversationID: "first"})
	if again, _ := a.variable("again", "ACME_HOME"); again != home {
		t.Fatalf("the conversation moved from %q to %q", home, again)
	}
	if _, err := os.Stat(filepath.Join(home, "state", "stale")); !errors.Is(err, os.ErrNotExist) || read("state/token") != "one" {
		t.Fatalf("account folder after a stale file: stale %v, token %q", err, read("state/token"))
	}

	a.run(t, "second", service.RunRequest{AccountID: "two"})
	other, _ := a.variable("second", "ACME_HOME")
	if other == home {
		t.Fatal("two accounts shared a home")
	}
	if data, _ := os.ReadFile(filepath.Join(other, "state", "token")); string(data) != "two" {
		t.Fatalf("second account's token = %q", data)
	}
	if _, err := os.Stat(filepath.Join(other, "state", "region")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the second account's folder holds the first's file: %v", err)
	}
}
