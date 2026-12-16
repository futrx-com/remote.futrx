package nativeauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// tokenResponse contains only what both native clients use to renew.
type tokenResponse struct {
	Access   string `json:"access_token"`
	Refresh  string `json:"refresh_token"`
	Lifetime int64  `json:"expires_in"`
}

// accountID reads the workspace identifier used by both pinned clients.
// This is a consistency check. The provider authenticates the token.
func accountID(access string) string {
	parts := strings.Split(access, ".")
	if len(parts) != 3 {
		return ""
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Auth struct {
			ID string `json:"chatgpt_account_id"`
		} `json:"https://api.openai.com/auth"`
	}
	if json.Unmarshal(data, &claims) != nil {
		return ""
	}
	return claims.Auth.ID
}

// exchange sends one renewal to the native clients' fixed token endpoint.
func exchange(ctx context.Context, id string, c credential) (json.RawMessage, error) {
	body := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Refresh}, "client_id": {"app_EMoamEEZ73f0CkXaXp7hrann"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://auth.openai.com/oauth/token", strings.NewReader(body.Encode()))
	if err != nil {
		return nil, adapter.ErrNotSignedIn
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, adapter.ErrNotSignedIn
	}
	defer resp.Body.Close()
	var token tokenResponse
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&token) != nil || token.Refresh == "" || token.Lifetime <= 0 || accountID(token.Access) != c.AccountID {
		return nil, adapter.ErrNotSignedIn
	}
	next := c
	next.Access, next.Refresh = token.Access, token.Refresh
	next.Expires = time.Now().Add(time.Duration(token.Lifetime) * time.Second).UnixMilli()
	return json.Marshal(login{id: next})
}
