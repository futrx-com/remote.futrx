package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// antigravityAccountsFile is agy's login file, relative to its home.
const antigravityAccountsFile = "antigravity-cli/antigravity-oauth-token"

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
	if string(written[antigravityAccountsFile]) != string(login) || string(written["other"]) != "kept" {
		t.Fatalf("WriteLogin() = %v", written)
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
