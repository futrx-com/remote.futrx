package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"golang.org/x/oauth2"
)

const appleIssuer = "https://appleid.apple.com"

type AppleAuthenticator struct {
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func NewAppleAuthenticator(baseURL, clientID, clientSecret string) *AppleAuthenticator {
	if !strings.HasPrefix(baseURL, "https://") || clientID == "" || clientSecret == "" {
		return nil
	}

	return &AppleAuthenticator{
		config: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  baseURL + "/auth/apple/callback",
			Scopes:       []string{"email"},
			Endpoint: oauth2.Endpoint{
				AuthURL:   appleIssuer + "/auth/authorize",
				TokenURL:  appleIssuer + "/auth/token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
		verifier: oidc.NewVerifier(appleIssuer,
			oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), &http.Client{Timeout: 10 * time.Second}), appleIssuer+"/auth/keys"),
			&oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{oidc.RS256}},
		),
	}
}

func (a *AppleAuthenticator) AuthorizationURL(state, nonce string) string {
	return a.config.AuthCodeURL(state,
		oauth2.SetAuthURLParam("response_mode", "form_post"),
		oauth2.SetAuthURLParam("nonce", nonce),
	)
}

func (a *AppleAuthenticator) CompleteLogin(ctx context.Context, s *Service, code, nonce, ip, userAgent string) (LoginResult, error) {
	token, err := a.config.Exchange(ctx, code)
	if err != nil {
		return LoginResult{}, err
	}
	raw, _ := token.Extra("id_token").(string)
	identity, err := a.verifier.Verify(ctx, raw)
	if err != nil {
		return LoginResult{}, err
	}
	var claims struct {
		Email    string          `json:"email"`
		Verified json.RawMessage `json:"email_verified"`
	}
	if err := identity.Claims(&claims); err != nil {
		return LoginResult{}, err
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	verified := string(claims.Verified)
	if identity.Nonce != nonce || identity.Subject == "" || email == "" ||
		(verified != "true" && verified != `"true"`) {
		return LoginResult{}, errors.New("invalid Apple identity")
	}
	user := User{Email: email, Sub: "apple:" + identity.Subject}
	// Apple accounts follow the same invitation and local-admin rules as Google accounts.
	if err := s.google.authorize(ctx, user); err != nil {
		return LoginResult{}, err
	}
	return s.completeLogin(ctx, user, auth.SignInMethodApple, ip, userAgent)
}
