package googleoauth

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// Client signs users in with Google over OAuth 2.0 and reads their profile
// from Google's userinfo endpoint. It implements service.OAuthProvider.
type Client struct {
	oauth *oauth2.Config
}

// New returns a Client for the given OAuth client credentials and callback URL,
// asking for the openid, email, and profile scopes.
func New(clientID, clientSecret, redirectURL string) *Client {
	return &Client{
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"openid", "email", "profile"},
			Endpoint:     google.Endpoint,
		},
	}
}

// AuthCodeURL returns Google's consent URL carrying state, for an online
// (no refresh token) sign-in.
func (c *Client) AuthCodeURL(state string) string {
	return c.oauth.AuthCodeURL(state, oauth2.AccessTypeOnline)
}

// ExchangeUser trades the callback's code for a token and returns the Google
// account it belongs to.
func (c *Client) ExchangeUser(ctx context.Context, code string) (service.User, error) {
	token, err := c.oauth.Exchange(ctx, code)
	if err != nil {
		return service.User{}, fmt.Errorf("token exchange failed: %w", err)
	}

	client := c.oauth.Client(ctx, token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		return service.User{}, fmt.Errorf("userinfo request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return service.User{}, fmt.Errorf("userinfo non-200: %s", resp.Status)
	}

	var userInfo struct {
		Sub     string `json:"id"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return service.User{}, fmt.Errorf("userinfo parse: %w", err)
	}
	return service.User{
		Email:   userInfo.Email,
		Sub:     userInfo.Sub,
		Name:    userInfo.Name,
		Picture: userInfo.Picture,
	}, nil
}
