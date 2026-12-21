// Package nativeauth handles single-provider auth.json entries for OpenCode and Pi.
package nativeauth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Accounts implements the shared account file and renewal contract.
type Accounts struct{}

// credential is an allowlist. CLI config, commands, extra logins and
// arbitrary metadata never enter the vault or the projected file.
type credential struct {
	Type      string    `json:"type"`
	Key       string    `json:"key,omitempty"`
	Access    string    `json:"access,omitempty"`
	Refresh   string    `json:"refresh"`
	Expires   int64     `json:"expires,omitempty"`
	AccountID string    `json:"accountId,omitempty"`
	MethodID  string    `json:"methodID,omitempty"`
	Metadata  *metadata `json:"metadata,omitempty"`
}

// metadata carries the ChatGPT workspace in current OpenCode credentials.
type metadata struct {
	ID string `json:"accountID"`
}

// login keeps exactly one vendor per Remote account.
type login map[string]credential

var providerID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}$`)

// Method configures a single native provider login with host-only renewal.
func Method(id, docs, instructions string) adapter.SignInMethod {
	return adapter.SignInMethod{
		ID: id, Label: "Provider login", Kind: adapter.AuthImported, SavedAccounts: true,
		Instructions: instructions,
		Key:          adapter.KeyForm{CreateURL: docs, CreateLabel: "Provider documentation"},
		Credentials: adapter.Credentials{
			Files: []string{fileName(id)}, AuthPolicy: adapter.ManagedOAuth(),
			StripEnv: []string{
				"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN",
				"OPENAI_API_KEY", "OPENAI_BASE_URL", "OPENAI_API_BASE", "OPENAI_ACCESS_TOKEN", "OPENAI_ORG_ID",
				"GOOGLE_API_KEY", "GEMINI_API_KEY", "OPENROUTER_API_KEY", "DEEPSEEK_API_KEY", "GITHUB_TOKEN", "GH_TOKEN",
				"OPENCODE_API_KEY", "OPENCODE_AUTH_CONTENT", "OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR",
				"PI_API_KEY", "PI_CODING_AGENT_SESSION_DIR",
			},
		},
	}
}

// fileName returns the native login path under the redirected CLI home.
func fileName(method string) string {
	if method == "opencode" {
		return "opencode/auth.json"
	}
	return "auth.json"
}

// entry decodes one provider, never a bundle of accounts.
func entry(raw []byte) (string, credential, bool) {
	var one login
	if json.Unmarshal(raw, &one) == nil && len(one) == 1 {
		for id, c := range one {
			return id, c, validProvider(id)
		}
	}
	return "", credential{}, false
}

// validProvider excludes property names with special meaning in JavaScript.
func validProvider(id string) bool {
	return providerID.MatchString(id) && id != "constructor" && id != "prototype"
}

// importedEntry also accepts OpenCode 2's one-credential export. Convert
// its key type to the auth.json format before applying the same checks.
func importedEntry(method, raw string) (string, credential, bool) {
	if method != "opencode" || !strings.HasPrefix(raw, "[") {
		return entry([]byte(raw))
	}
	var exported []struct {
		IntegrationID string     `json:"integrationID"`
		Value         credential `json:"value"`
	}
	if json.Unmarshal([]byte(raw), &exported) != nil || len(exported) != 1 {
		return "", credential{}, false
	}
	item := exported[0]
	if item.Value.Type == "key" {
		item.Value.Type = "api"
	}
	return item.IntegrationID, item.Value, validProvider(item.IntegrationID)
}

// ReadLogin accepts a native login or the provider:key shorthand. Pi
// can execute commands and resolve variables in a key. Accept literals only.
func (Accounts) ReadLogin(method string, files map[string][]byte) (json.RawMessage, error) {
	raw := strings.TrimSpace(string(files[fileName(method)]))
	keyType, oauthID := "api_key", "openai-codex"
	if method == "opencode" {
		keyType, oauthID = "api", "openai"
	}
	id, c, ok := importedEntry(method, raw)
	if !ok {
		vendor, key, found := strings.Cut(raw, ":")
		if !found || !validProvider(vendor) {
			return nil, adapter.ErrNotSignedIn
		}
		id, c = vendor, credential{Type: keyType, Key: key}
	}
	switch c.Type {
	case keyType:
		if c.Key == "" || strings.HasPrefix(c.Key, "!") || strings.ContainsAny(c.Key, "$ \t\r\n\x00{}") || c.Refresh != "" || c.Access != "" {
			return nil, adapter.ErrNotSignedIn
		}
		c = credential{Type: keyType, Key: c.Key}
	case "oauth":
		account := accountID(c.Access)
		if id != oauthID || c.Key != "" || c.Refresh == "" || c.Expires <= 0 || account == "" ||
			(c.AccountID != "" && c.AccountID != account) ||
			(c.Metadata != nil && c.Metadata.ID != "" && c.Metadata.ID != account) {
			return nil, adapter.ErrNotSignedIn
		}
		c.AccountID = account
		c.Metadata = nil
		if method == "opencode" {
			if c.MethodID != "" && c.MethodID != "chatgpt-browser" && c.MethodID != "chatgpt-headless" {
				return nil, adapter.ErrNotSignedIn
			}
			c.Metadata = &metadata{ID: account}
		} else {
			c.MethodID = ""
		}
	default:
		return nil, adapter.ErrNotSignedIn
	}
	return json.Marshal(login{id: c})
}

// WriteLogin replaces the whole file to remove any foreign entries. An
// access-only OAuth projection needs an empty string in the refresh field.
func (Accounts) WriteLogin(method string, _ map[string][]byte, raw json.RawMessage) (map[string][]byte, error) {
	id, c, ok := entry(raw)
	if !ok {
		return nil, adapter.ErrNotSignedIn
	}
	data := []byte(raw)
	if c.Type != "oauth" {
		data, _ = json.Marshal(map[string]map[string]string{id: {"type": c.Type, "key": c.Key}})
	}
	return map[string][]byte{fileName(method): data}, nil
}

// AccountIdentity keeps a stable subscription identifier across rotations
// or a digest of the literal API key. Neither value appears in snapshots.
func (Accounts) AccountIdentity(_ string, raw json.RawMessage) map[string]string {
	id, c, ok := entry(raw)
	if !ok {
		return nil
	}
	if c.Type == "oauth" && c.AccountID != "" && accountID(c.Access) == c.AccountID {
		return map[string]string{"subscription": id + "/" + c.AccountID}
	}
	if c.Key != "" {
		return map[string]string{"key": fmt.Sprintf("%x", sha256.Sum256([]byte(c.Key)))}
	}
	return nil
}

// DescribeAccount checks the staged native file without invoking a CLI
// that might consume a rotating login. Provider acceptance occurs on use.
func (a Accounts) DescribeAccount(ctx context.Context, l adapter.Login) (adapter.AccountProfile, error) {
	data, err := l.Machine.ReadFile(ctx, fileName(l.Method), 0)
	if err != nil {
		return adapter.AccountProfile{}, err
	}
	id, c, ok := entry(data)
	if !ok || len(a.AccountIdentity(l.Method, data)) == 0 {
		return adapter.AccountProfile{}, adapter.ErrNotSignedIn
	}
	kind := "API key"
	if c.Type == "oauth" {
		kind = "OAuth"
	}
	return adapter.AccountProfile{Plan: id + " · " + kind}, nil
}

// ModelProvider pins discovery and model selection to the saved vendor.
func (Accounts) ModelProvider(raw json.RawMessage) string {
	id, _, ok := entry(raw)
	if !ok {
		return ""
	}
	return id
}

// Renewal follows the OpenAI Codex grant shared by OpenCode and Pi.
// Only Remote performs the exchange. The endpoint and public client ID
// are fixed, and errors never contain the request or response body.
func (Accounts) Renewal(raw json.RawMessage) (adapter.Renewal, bool) {
	id, c, ok := entry(raw)
	if !ok || (id != "openai" && id != "openai-codex") || c.Type != "oauth" || c.Refresh == "" || c.AccountID == "" || accountID(c.Access) != c.AccountID {
		return adapter.Renewal{}, false
	}
	return adapter.Renewal{Exchange: func(ctx context.Context) (json.RawMessage, error) { return exchange(ctx, id, c) }}, true
}

// AccessOnly projects an API key or an unexpired non-renewable OAuth login.
func (Accounts) AccessOnly(raw json.RawMessage, through time.Time) (json.RawMessage, bool) {
	id, c, ok := entry(raw)
	if !ok {
		return nil, false
	}
	if c.Type == "oauth" {
		if !time.UnixMilli(c.Expires).After(through) || c.Access == "" || c.AccountID == "" || accountID(c.Access) != c.AccountID {
			return nil, false
		}
		c.Refresh = ""
	} else if (c.Type != "api" && c.Type != "api_key") || c.Key == "" || c.Refresh != "" {
		return nil, false
	}
	data, err := json.Marshal(login{id: c})
	return data, err == nil
}
