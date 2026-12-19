package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// tokenFile is the part of agy's login file that holds the Google login
// and names its account: the OAuth tokens and the email of the ID token.
// One saved account's login is the whole file.
type tokenFile struct {
	Token struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	} `json:"token"`
	Email string `json:"id_token_email"`
}

// readLogin returns the login files hold: agy's login file as it is. It
// returns an error wrapping adapter.ErrNotSignedIn when the file is missing
// or holds no Google tokens.
func readLogin(files map[string][]byte) (json.RawMessage, error) {
	_, unified := files[sessionFile]
	name := activeLoginFile(unified)
	data := files[name]
	if _, ok := parseTokenFile(data); !ok {
		return nil, fmt.Errorf("%w: %s holds no Google login", adapter.ErrNotSignedIn, name)
	}
	return json.RawMessage(data), nil
}

// activeLoginFile follows agy's selection even if a stale token for another
// account remains at the other path.
func activeLoginFile(unified bool) string {
	if unified {
		return loginFile
	}
	return legacyLoginFile
}

// writeLogin keeps both generations of agy on the same account. The runner
// writes files in manifest order, so the marker is published last.
func writeLogin(files map[string][]byte, login json.RawMessage) (map[string][]byte, error) {
	if _, ok := parseTokenFile(login); !ok {
		return nil, ErrNotAntigravityLogin
	}
	written := make(map[string][]byte, len(files)+3)
	for name, data := range files {
		written[name] = data
	}
	written[loginFile] = login
	written[legacyLoginFile] = login
	written[sessionFile] = []byte{}
	return written, nil
}

// accountIdentity reads the Google account a login signs in as: the
// trimmed, lowercased email of its ID token. It is empty when the login
// records none.
func accountIdentity(login json.RawMessage) map[string]string {
	identity := map[string]string{}
	if file, ok := parseTokenFile(login); ok {
		if email := strings.ToLower(strings.TrimSpace(file.Email)); email != "" {
			identity["email"] = email
		}
	}
	return identity
}

// machineLogin reads the active token without running the CLI. A missing
// marker selects legacy storage. Other errors must not switch accounts.
func machineLogin(ctx context.Context, machine adapter.Machine) (tokenFile, error) {
	if machine == nil {
		return tokenFile{}, ErrNoMachine
	}
	_, err := machine.ReadFile(ctx, sessionFile, 0)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return tokenFile{}, fmt.Errorf("read the Antigravity session marker: %w", err)
	}
	name := activeLoginFile(err == nil)
	data, err := machine.ReadFile(ctx, name, 0)
	if err != nil {
		return tokenFile{}, fmt.Errorf("%w: read the Antigravity login: %v", adapter.ErrNotSignedIn, err)
	}
	file, ok := parseTokenFile(data)
	if !ok {
		return tokenFile{}, fmt.Errorf("%w: %s holds no Google login", adapter.ErrNotSignedIn, name)
	}
	return file, nil
}

// describeAccount asks agy, in machine's home, for its model catalog, which
// it loads only with a usable login, and returns the login's email. agy
// reports no plan headlessly.
func describeAccount(ctx context.Context, machine adapter.Machine) (adapter.AccountProfile, error) {
	file, err := machineLogin(ctx, machine)
	if err != nil {
		return adapter.AccountProfile{}, err
	}
	if output, err := machine.CombinedOutput(ctx, "models"); err != nil {
		if isSignInError(string(output)) || isSignInError(err.Error()) {
			return adapter.AccountProfile{}, fmt.Errorf("%w: agy refused the Google login: %v", adapter.ErrNotSignedIn, err)
		}
		return adapter.AccountProfile{}, fmt.Errorf("check the Antigravity login with agy models: %w", err)
	}
	return adapter.AccountProfile{Email: strings.TrimSpace(file.Email)}, nil
}

// parseTokenFile returns agy's login file, and whether it holds a Google
// refresh or access token.
func parseTokenFile(data []byte) (tokenFile, bool) {
	var file tokenFile
	if json.Unmarshal(data, &file) != nil {
		return tokenFile{}, false
	}
	return file, strings.TrimSpace(file.Token.RefreshToken) != "" || strings.TrimSpace(file.Token.AccessToken) != ""
}
