package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// authStatus is the part of `claude auth status --json` that recognizes a
// subscription login.
type authStatus struct {
	LoggedIn         bool   `json:"loggedIn"`
	AuthMethod       string `json:"authMethod"`
	Email            string `json:"email"`
	SubscriptionType string `json:"subscriptionType"`
}

// describeAccount checks the login in machine's home: it must hold usable
// subscription tokens, which `claude auth status` reads only from local
// files, and the CLI must take it as a claude.ai login. It returns the
// account's email, the CLI's own or else the login's profile's, and plan.
func describeAccount(ctx context.Context, machine adapter.Machine) (adapter.AccountProfile, error) {
	files, err := readLoginFiles(ctx, machine)
	if err != nil {
		return adapter.AccountProfile{}, err
	}
	credentials, err := jsonObject(files, credentialsFile)
	if err != nil {
		return adapter.AccountProfile{}, err
	}
	if len(credentials[oauthKey]) == 0 {
		return adapter.AccountProfile{}, ErrNotSubscriptionLogin
	}
	if err := checkOAuthUsable(credentials[oauthKey], time.Now()); err != nil {
		return adapter.AccountProfile{}, err
	}
	// The CLI exits non-zero when signed out but still prints its status, so
	// the output decides and the exit status only explains a missing one.
	output, runErr := machine.Output(ctx, "auth", "status", "--json")
	status, err := parseAuthStatus(output)
	if err != nil {
		if runErr != nil {
			err = runErr
		}
		return adapter.AccountProfile{}, fmt.Errorf("validate Claude account: %w", err)
	}
	if !status.LoggedIn || status.AuthMethod != claudeAIAuthMethod {
		return adapter.AccountProfile{}, ErrNotRecognized
	}
	email := status.Email
	if email == "" {
		// `claude auth status` may have refreshed the tokens, never the
		// profile, so the profile read before is still the login's.
		config, _ := jsonObject(files, globalConfigFile)
		email = profileEmail(config[profileKey])
	}
	return adapter.AccountProfile{Email: email, Plan: status.SubscriptionType}, nil
}

// checkLogin returns nil when machine's home holds a subscription login the
// CLI can still use, in .credentials.json or the older credentials.json,
// and an error wrapping adapter.ErrNotSignedIn otherwise.
func checkLogin(ctx context.Context, machine adapter.Machine) error {
	reason := error(adapter.ErrNotSignedIn)
	for _, name := range []string{credentialsFile, legacyCredentialsFile} {
		data, err := machine.ReadFile(ctx, name, 0)
		if err != nil {
			continue
		}
		credentials, err := jsonObject(map[string][]byte{name: data}, name)
		if err != nil || len(credentials[oauthKey]) == 0 {
			continue
		}
		err = checkOAuthUsable(credentials[oauthKey], time.Now())
		if err == nil {
			return nil
		}
		reason = fmt.Errorf("%w: %w", adapter.ErrNotSignedIn, err)
	}
	return reason
}

// readLoginFiles returns the login files in machine's home, by name,
// leaving out the ones that do not exist.
func readLoginFiles(ctx context.Context, machine adapter.Machine) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, name := range []string{credentialsFile, globalConfigFile} {
		data, err := machine.ReadFile(ctx, name, 0)
		switch {
		case err == nil:
			files[name] = data
		case !errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
	}
	return files, nil
}

// checkOAuthUsable rejects tokens the CLI can no longer use: an access token
// that expired without a refresh token. `claude auth status` reads only
// local files, so such a login would otherwise pass.
func checkOAuthUsable(raw json.RawMessage, now time.Time) error {
	var oauth struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		ExpiresAt    int64  `json:"expiresAt"`
	}
	if err := json.Unmarshal(raw, &oauth); err != nil {
		return fmt.Errorf("%w: its tokens are not valid JSON", ErrNotSubscriptionLogin)
	}
	if oauth.RefreshToken != "" {
		return nil
	}
	if oauth.AccessToken == "" || (oauth.ExpiresAt > 0 && oauth.ExpiresAt <= now.UnixMilli()) {
		return ErrLoginExpired
	}
	return nil
}

// parseAuthStatus decodes `claude auth status --json`, skipping any text the
// CLI printed before the JSON object.
func parseAuthStatus(output []byte) (authStatus, error) {
	output = bytes.TrimSpace(output)
	if start := bytes.IndexByte(output, '{'); start > 0 {
		output = output[start:]
	}
	var status authStatus
	if err := json.Unmarshal(output, &status); err != nil {
		return authStatus{}, fmt.Errorf("decode claude auth status: %w", err)
	}
	return status, nil
}
