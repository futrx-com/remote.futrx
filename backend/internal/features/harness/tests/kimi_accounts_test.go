package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// kimiAccountsFile is where Kimi Code keeps a global-region login, relative
// to its home.
const kimiAccountsFile = "credentials/kimi-code-env-0e4f99c69cc27850.json"

// kimiAccountsToken returns an unsigned JWT with claims, shaped like Kimi's.
func kimiAccountsToken(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload, _ := json.Marshal(claims)
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

// kimiAccountsCredential returns a Kimi credentials file for user whose
// refresh token expires at expires.
func kimiAccountsCredential(user string, expires time.Time) []byte {
	data, _ := json.Marshal(map[string]any{
		"access_token":  kimiAccountsToken(map[string]any{"user_id": user, "sub": "subject-" + user, "exp": expires.Add(-time.Hour).Unix()}),
		"refresh_token": kimiAccountsToken(map[string]any{"user_id": user, "sub": "subject-" + user, "exp": expires.Unix()}),
		"expires_at":    expires.Unix(),
		"token_type":    "Bearer",
	})
	return data
}

// TestKimiAccountsKeepTheWholeCredentialsFolder checks Kimi's account
// keeper: a login is every file of the credentials folder, named by the
// Kimi user its tokens carry; writing one replaces the folder's files and
// keeps others; and a folder without a token is not signed in.
func TestKimiAccountsKeepTheWholeCredentialsFolder(t *testing.T) {
	a := kimi.Adapter{}
	if err := adapter.Validate(a); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	expires := time.Now().Add(30 * 24 * time.Hour)
	files := map[string][]byte{kimiAccountsFile: kimiAccountsCredential("user-1", expires), "credentials/notes.txt": []byte("kept with the login")}
	login, err := a.ReadLogin("subscription", files)
	if err != nil {
		t.Fatalf("ReadLogin() = %v", err)
	}
	if identity := a.AccountIdentity("subscription", login); identity["user"] != "user-1" || len(identity) != 1 {
		t.Fatalf("AccountIdentity() = %v", identity)
	}

	other := map[string][]byte{"credentials/kimi-code-env-old.json": kimiAccountsCredential("user-2", expires), "config.toml": []byte("default_model = \"k3\"")}
	written, err := a.WriteLogin("subscription", other, login)
	if err != nil {
		t.Fatalf("WriteLogin() = %v", err)
	}
	if _, stale := written["credentials/kimi-code-env-old.json"]; stale {
		t.Fatal("WriteLogin kept the previous account's credentials file")
	}
	if string(written[kimiAccountsFile]) != string(files[kimiAccountsFile]) || string(written["credentials/notes.txt"]) != "kept with the login" ||
		string(written["config.toml"]) != "default_model = \"k3\"" {
		t.Fatalf("WriteLogin() = %v", written)
	}

	if _, err := a.ReadLogin("subscription", map[string][]byte{"credentials/notes.txt": []byte("{}")}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("ReadLogin(no token) = %v, want ErrNotSignedIn", err)
	}
	if _, err := a.WriteLogin("subscription", nil, json.RawMessage(`{"files":{"elsewhere/token.json":"e30="}}`)); !errors.Is(err, kimi.ErrNotKimiLogin) {
		t.Fatalf("WriteLogin(outside the folder) = %v, want ErrNotKimiLogin", err)
	}
	if patterns := a.SessionFiles("session_1"); len(patterns) != 1 || patterns[0] != "sessions/*/session_1/agents/main/wire.jsonl" {
		t.Fatalf("SessionFiles() = %v", patterns)
	}
}

// TestKimiAccountsDescribeChecksTheRefreshToken checks that a saved Kimi
// login is usable while its refresh token has not expired, and is not
// signed in once it has, or when the home holds no login.
func TestKimiAccountsDescribeChecksTheRefreshToken(t *testing.T) {
	a := kimi.Adapter{}
	for _, test := range []struct {
		name  string
		files map[string]string
		ok    bool
	}{
		{"valid", map[string]string{kimiAccountsFile: string(kimiAccountsCredential("user-1", time.Now().Add(time.Hour)))}, true},
		{"expired", map[string]string{kimiAccountsFile: string(kimiAccountsCredential("user-1", time.Now().Add(-time.Hour)))}, false},
		{"missing", map[string]string{"config.toml": ""}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			machine := &adapterFakeMachine{files: test.files}
			profile, err := a.DescribeAccount(context.Background(), adapter.Login{Method: "subscription", Machine: machine})
			if test.ok && err != nil {
				t.Fatalf("DescribeAccount() = %v", err)
			}
			if !test.ok && !errors.Is(err, adapter.ErrNotSignedIn) {
				t.Fatalf("DescribeAccount() = %+v, %v; want ErrNotSignedIn", profile, err)
			}
		})
	}
	if _, err := a.DescribeAccount(context.Background(), adapter.Login{}); !errors.Is(err, kimi.ErrNoMachine) {
		t.Fatalf("DescribeAccount(no machine) = %v", err)
	}
}

// TestKimiAccountsIdentityFallsBackToTheSubject checks that a token without
// a user_id claim names its account by subject.
func TestKimiAccountsIdentityFallsBackToTheSubject(t *testing.T) {
	credential, _ := json.Marshal(map[string]any{"refresh_token": kimiAccountsToken(map[string]any{"sub": "subject-9"})})
	login, err := kimi.Adapter{}.ReadLogin("subscription", map[string][]byte{kimiAccountsFile: credential})
	if err != nil {
		t.Fatal(err)
	}
	if identity := (kimi.Adapter{}).AccountIdentity("subscription", login); fmt.Sprint(identity) != "map[user:subject-9]" {
		t.Fatalf("AccountIdentity() = %v", identity)
	}
}
