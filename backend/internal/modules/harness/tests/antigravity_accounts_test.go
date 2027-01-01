package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/transport"
)

// Credential paths relative to .gemini.
const (
	antigravityAccountsFile = "antigravity-cli/antigravity-oauth-token"
	antigravityUnifiedFile  = antigravityAccountsFile + "-unified"
	antigravitySessionFile  = antigravityUnifiedFile + "-session"
)

// antigravityAccountsLogin is an agy login file for email, shaped as agy
// 1.5.30 writes it.
func antigravityAccountsLogin(email string) []byte {
	data, _ := json.Marshal(map[string]any{
		"token":          map[string]any{"access_token": "ya29.access", "token_type": "Bearer", "refresh_token": "1//refresh", "expiry": "2026-12-13T17:55:08Z", "expires_in": 3599},
		"auth_method":    "consumer",
		"id_token_email": email,
	})
	return data
}

// TestAntigravityAccountsKeepTheLoginFile checks agy's account keeper: a
// login is agy's whole login file, named by its Google email; writing one
// replaces the file and keeps the home's others; a file without tokens is
// not signed in.
func TestAntigravityAccountsKeepTheLoginFile(t *testing.T) {
	a := antigravity.Adapter{}
	if err := adapter.Validate(a); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	login, err := a.ReadLogin("google", map[string][]byte{antigravityAccountsFile: antigravityAccountsLogin(" Ana@Example.com ")})
	if err != nil {
		t.Fatalf("ReadLogin() = %v", err)
	}
	if identity := a.AccountIdentity("google", login); identity["email"] != "ana@example.com" || len(identity) != 1 {
		t.Fatalf("AccountIdentity() = %v", identity)
	}
	written, err := a.WriteLogin("google", map[string][]byte{antigravityAccountsFile: antigravityAccountsLogin("bo@example.com"), "other": []byte("kept")}, login)
	if err != nil {
		t.Fatalf("WriteLogin() = %v", err)
	}
	marker, exists := written[antigravitySessionFile]
	if !exists || len(marker) != 0 || string(written[antigravityUnifiedFile]) != string(login) ||
		string(written[antigravityAccountsFile]) != string(login) || string(written["other"]) != "kept" {
		t.Fatal("WriteLogin did not replace both tokens, create an empty marker and keep unrelated files")
	}
	if _, err := a.ReadLogin("google", map[string][]byte{antigravityAccountsFile: []byte(`{"auth_method":"consumer"}`)}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("ReadLogin(no tokens) = %v, want ErrNotSignedIn", err)
	}
	if _, err := a.ReadLogin("google", nil); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("ReadLogin(no file) = %v, want ErrNotSignedIn", err)
	}
	if _, err := a.WriteLogin("google", nil, json.RawMessage(`{"token":{}}`)); !errors.Is(err, antigravity.ErrNotAntigravityLogin) {
		t.Fatalf("WriteLogin(no tokens) = %v, want ErrNotAntigravityLogin", err)
	}
	if patterns := a.SessionFiles("01693560-a00f-40c7-b33b-b2cd091996b1"); len(patterns) != 1 ||
		patterns[0] != "antigravity-cli/conversations/01693560-a00f-40c7-b33b-b2cd091996b1.db" {
		t.Fatalf("SessionFiles() = %v", patterns)
	}
}

// TestAntigravityAccountsDescribeAsksForModels checks that a saved login is
// usable when `agy models` loads the catalog with it, not signed in when
// agy asks to sign in, and that its profile carries the login's email.
func TestAntigravityAccountsDescribeAsksForModels(t *testing.T) {
	a := antigravity.Adapter{}
	files := map[string]string{antigravityAccountsFile: string(antigravityAccountsLogin("ana@example.com"))}
	signedIn := &adapterFakeMachine{files: files, outputs: func(args []string) ([]byte, error) {
		if len(args) != 1 || args[0] != "models" {
			return nil, errors.New("unexpected command")
		}
		return []byte("Gemini 4 Hydrogen (High)\n"), nil
	}}
	profile, err := a.DescribeAccount(context.Background(), adapter.Login{Method: "google", Machine: signedIn})
	if err != nil || profile.Email != "ana@example.com" {
		t.Fatalf("DescribeAccount() = %+v, %v", profile, err)
	}

	refused := &adapterFakeMachine{files: files, outputs: func([]string) ([]byte, error) {
		return []byte("Error: Please sign in to view available models."), errors.New("exit status 1")
	}}
	if _, err := a.DescribeAccount(context.Background(), adapter.Login{Method: "google", Machine: refused}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("DescribeAccount(refused) = %v, want ErrNotSignedIn", err)
	}
	if _, err := a.DescribeAccount(context.Background(), adapter.Login{Method: "google", Machine: &adapterFakeMachine{files: map[string]string{}}}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("DescribeAccount(no login) = %v, want ErrNotSignedIn", err)
	}
}

func TestAntigravitySessionMarkerSelectsAccount(t *testing.T) {
	a := antigravity.Adapter{}
	legacy, unified := antigravityAccountsLogin("old@example.test"), antigravityAccountsLogin("new@example.test")
	files := map[string][]byte{antigravityAccountsFile: legacy, antigravityUnifiedFile: unified}
	for _, test := range []struct {
		marker bool
		want   []byte
	}{{false, legacy}, {true, unified}} {
		if test.marker {
			files[antigravitySessionFile] = []byte{}
		}
		got, err := a.ReadLogin("google", files)
		if err != nil || string(got) != string(test.want) {
			t.Fatalf("marker=%v selected wrong login (%v)", test.marker, err)
		}
	}
	delete(files, antigravityUnifiedFile)
	if _, err := a.ReadLogin("google", files); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("missing active token fell back to a stale account: %v", err)
	}
}

func TestAntigravityAccountLoginAndValidation(t *testing.T) {
	const cli = `#!/bin/sh
set -eu
[ "$AGY_CLI_DISABLE_AUTO_UPDATE" = true ]
[ "$AGY_CLI_FORCE_FILE_TOKEN_STORAGE" = 1 ]
dir="$HOME/.gemini/antigravity-cli"
token="$dir/antigravity-oauth-token"
if [ "$1" = login ]; then
  [ "$2" = --no-browser ]
  echo 'https://accounts.google.com/o/oauth2/auth?test'
  read -r code
  mkdir -p "$dir"
  if [ "$code" = choose ]; then
    printf '\nSelect a plan for user@example.test:\n  1. g1-pro-tier\n  2. Team plan\nEnter plan '
    sleep 0.02
    printf 'number (1-2, or q to cancel): '
    read -r plan
    [ "$plan" = 2 ]
  fi
  if [ "$code" != legacy ]; then
    token="$token-unified"
    touch "$token-session"
  fi
  echo '{"token":{"refresh_token":"test"},"id_token_email":"user@example.test"}' > "$token"
elif [ "$1" = --help ]; then
  echo 'Usage: agy'
else
  [ "$1" = models ]
  [ -s "$token-unified" ]
  [ -f "$token-unified-session" ] && [ ! -s "$token-unified-session" ] || exit 1
  echo 'Example model'
fi
`
	for _, mode := range []string{"legacy", "unified", "choose"} {
		t.Run(mode, func(t *testing.T) {
			bin, home := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(cli), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("HOME", home)
			t.Setenv("AGY_CLI_DISABLE_AUTO_UPDATE", "false")
			factory, err := antigravity.NewFactory(service.HostEnvironment{Home: home, Environ: os.Environ})
			if err != nil {
				t.Fatal(err)
			}
			catalog, err := module.NewCatalog(factory)
			if err != nil {
				t.Fatal(err)
			}
			store := authNewFakeAccountStore(auth.AccountSet{})
			runtime, err := catalog.Build(module.BuildDependencies{
				Accounts: auth.NewAccountVault(store, authAllowAccountUse{}),
				Launcher: process.New(os.Environ),
			})
			if err != nil {
				t.Fatal(err)
			}
			binding, ok := runtime.AuthBinding(service.ProviderAntigravity)
			if !ok {
				t.Fatal("missing auth binding")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			defer binding.CancelCode(context.Background())
			if _, err := binding.StartAccountLogin(ctx, "work", ""); err != nil {
				t.Fatal(err)
			}
			if runtime.AccessReady() {
				t.Fatal("starting an Antigravity login completed onboarding before sign-in")
			}
			if mode == "choose" {
				antigravityChoosePlan(t, ctx, binding)
			} else if err := binding.SubmitCode(ctx, mode); err != nil {
				t.Fatal(err)
			}
			accounts, err := store.HarnessAccounts(ctx, service.ProviderAntigravity)
			if err != nil || len(accounts.Accounts) != 1 || accounts.Accounts[0].Email != "user@example.test" {
				t.Fatalf("login was not saved: %v", err)
			}
			if !binding.Snapshot().Authenticated {
				t.Fatal("empty session marker rejected by host sign-in check")
			}
			if !runtime.AccessReady() {
				t.Fatal("a saved Antigravity login alone should complete onboarding")
			}
			// A new project has no credentials until its first run. Discovery
			// must recognize the host login even though the marker is empty.
			provider := runtime.Lookup(service.ProviderAntigravity).(service.CapabilityProvider)
			caps, err := provider.Capabilities(ctx, service.CapabilityRequest{ContainerName: "new-project"})
			if err != nil || caps.Source != service.CapabilitySourceLive {
				t.Fatalf("project discovery after login: source=%s, err=%v", caps.Source, err)
			}
		})
	}
}

// antigravityChoosePlan exercises the HTTP and snapshot contract against
// the same pseudo-terminal as a saved-account sign-in.
func antigravityChoosePlan(t *testing.T, ctx context.Context, binding auth.Binding) {
	t.Helper()
	mux := transportSignInMux([]auth.Binding{binding}, nil, transport.Config{AuthenticationDisabled: true})
	submit := func(step, input string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/antigravity/login/"+step, strings.NewReader(input))
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("submit: status %d, want %d, body %s", rec.Code, want, rec.Body)
		}
		return rec.Body.String()
	}
	submit("code", `{"code":"choose\n1"}`, http.StatusBadRequest)
	submit("plan", `{"promptId":"stale","number":1}`, http.StatusBadRequest)
	body := submit("code", `{"code":"choose"}`, http.StatusAccepted)
	var result struct {
		Login   auth.LoginSnapshot `json:"login"`
		Success bool               `json:"success"`
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	prompt := result.Login.PlanPrompt
	if result.Success || !result.Login.Active || result.Login.AwaitingCode || result.Login.Completed ||
		prompt == nil || prompt.ID == "" || !slices.Equal(prompt.Plans, []string{"g1-pro-tier", "Team plan"}) {
		t.Fatalf("expected a pending plan choice, got %s", body)
	}
	if strings.Contains(body, `"choose"`) || strings.Contains(body, "user@example.test") || strings.Contains(body, "accounts.google.com") {
		t.Fatal("terminal output exposed in plan response")
	}
	state := binding.Snapshot()
	if state.Login.PlanPrompt == nil || state.Login.PlanPrompt.ID != prompt.ID || state.Authenticated || state.Accounts == nil || len(state.Accounts.Items) != 0 {
		t.Fatalf("account should still be pending: %+v", state)
	}
	submit("code", `{"code":"1"}`, http.StatusBadRequest)
	submit("plan", `{"promptId":"stale","number":1}`, http.StatusBadRequest)
	submit("plan", `{"promptId":"`+prompt.ID+`","number":0}`, http.StatusBadRequest)
	submit("plan", `{"promptId":"`+prompt.ID+`","number":3}`, http.StatusBadRequest)
	answer := `{"promptId":"` + prompt.ID + `","number":2}`
	var saved auth.Snapshot
	body = submit("plan", answer, http.StatusOK)
	if err := json.Unmarshal([]byte(body), &saved); err != nil || !saved.Authenticated || !saved.Login.Completed ||
		saved.Accounts == nil || len(saved.Accounts.Items) != 1 {
		t.Fatalf("plan selection: %s (%v)", body, err)
	}
	submit("plan", answer, http.StatusBadRequest)
	if login := binding.Snapshot().Login; !login.Completed || login.PlanPrompt != nil {
		t.Fatalf("unexpected login after plan selection: %+v", login)
	}
}

func TestAntigravityLoginPlans(t *testing.T) {
	a := antigravity.Adapter{}
	const menu = "Select a plan for user@example.test:\r\n  1. g1-pro-tier\r\nEnter plan number (1-1, or q to cancel):"
	if got := a.LoginPlans("pasted\r\n\r\n" + menu + " "); !slices.Equal(got, []string{"g1-pro-tier"}) {
		t.Fatalf("single plan: %q", got)
	}
	for _, partial := range []string{
		"", menu[:len(menu)-1], strings.Replace(menu, "1-1", "1-2", 1),
		strings.Replace(menu, "1. ", "2. ", 1), menu + " 1\r\nSigned in.",
		"1. Echoed text\nEnter plan number (1-1, or q to cancel):",
	} {
		if got := a.LoginPlans(partial); got != nil {
			t.Fatalf("offered %q for incomplete or invalid menu %q", got, partial)
		}
	}
}

func TestAntigravityLoginCancelAndRetry(t *testing.T) {
	script := authWriteScript(t, `
printf 'https://code.test/authorize?private\n'
read -r code
printf '\nSelect a plan:\n  1. \033[32mPersonal\033[0m\nEnter plan number (1-1, or q to cancel): '
read -r plan
echo "Plan is unavailable"
exit 1
`)
	svc := auth.NewCodeService(auth.CodeConfig{
		Command: script, Launcher: authTestLauncher(),
		URLPattern:   regexp.MustCompile(`https://code\.test/\S+`),
		ReadPlans:    antigravity.Adapter{}.LoginPlans,
		LoginTimeout: 10 * time.Second, URLReadTimeout: 3 * time.Second, ExitTimeout: 3 * time.Second,
	})
	ctx := t.Context()
	defer svc.Cancel(context.Background())
	start := func() auth.LoginPlanSelection {
		t.Helper()
		if _, err := svc.Start(ctx); err != nil {
			t.Fatal(err)
		}
		if err := svc.SubmitCode(ctx, "private-code"); err != nil {
			t.Fatal(err)
		}
		prompt := svc.Status().Login.PlanPrompt
		if prompt == nil || !slices.Equal(prompt.Plans, []string{"Personal"}) {
			t.Fatalf("unexpected prompt: %+v", prompt)
		}
		return auth.LoginPlanSelection{PromptID: prompt.ID, Number: 1}
	}
	old := start()
	if err := svc.Cancel(ctx); err != nil || svc.Status().Login != (auth.CodeLoginState{}) {
		t.Fatalf("cancel plan prompt: %v", err)
	}
	current := start()
	if err := svc.SubmitPlan(ctx, old); !errors.Is(err, auth.ErrLoginPlan) {
		t.Fatalf("old prompt answered new login: %v", err)
	}
	err := svc.SubmitPlan(ctx, current)
	if err == nil || !strings.Contains(err.Error(), "Plan is unavailable") || strings.Contains(err.Error(), "private") {
		t.Fatal("expected a plan error without the echoed code or login link")
	}
}
