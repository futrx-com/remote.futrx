package codex

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// codexTokenClaims include identity from the ID token and expiry from the access token.
type codexTokenClaims struct {
	ExpiresAt int64  `json:"exp"`
	Email     string `json:"email"`
	Auth      struct {
		ChatGPTAccountID string `json:"chatgpt_account_id"`
		ChatGPTUserID    string `json:"chatgpt_user_id"`
		UserID           string `json:"user_id"`
	} `json:"https://api.openai.com/auth"`
}

// AccountIdentity reads which ChatGPT account and user a Codex auth.json
// signs in as. The id_token signature is not verified: identity only checks
// that a login still belongs to its saved account, and a login is saved only
// after the app server has described and refreshed it. An API-key or
// unreadable login names no account. Saved accounts read it through the
// adapter's AccountIdentity; it is exported so tests can check every
// credential shape the CLI writes.
func AccountIdentity(credential json.RawMessage) auth.AccountIdentity {
	var file struct {
		AuthMode string `json:"auth_mode"`
		Tokens   *struct {
			IDToken   string `json:"id_token"`
			AccountID string `json:"account_id"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(credential, &file); err != nil || file.Tokens == nil ||
		strings.EqualFold(strings.TrimSpace(file.AuthMode), "apikey") {
		return nil
	}
	claims := parseCodexToken(file.Tokens.IDToken)
	identity := auth.AccountIdentity{}
	// set records the first non-empty candidate for key.
	set := func(key string, candidates ...string) {
		for _, value := range candidates {
			if value = strings.TrimSpace(value); value != "" {
				identity[key] = value
				return
			}
		}
	}
	set("account", file.Tokens.AccountID, claims.Auth.ChatGPTAccountID)
	// The user ID names the person within a possibly shared workspace
	// account. The email can change, so it stands in only without one.
	set("user", claims.Auth.ChatGPTUserID, claims.Auth.UserID)
	if identity["user"] == "" {
		set("email", strings.ToLower(claims.Email))
	}
	return identity
}

// parseCodexToken decodes the claims of a JWT without verifying it. A
// malformed token yields no claims.
func parseCodexToken(token string) codexTokenClaims {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return codexTokenClaims{}
	}
	// JWTs omit base64 padding, but tolerate a token that kept it.
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return codexTokenClaims{}
	}
	var claims codexTokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return codexTokenClaims{}
	}
	return claims
}
