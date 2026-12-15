package kimi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// accountLogin is one saved account's Kimi Code login: every file of the
// credentials folder, by its path relative to the Kimi home, such as
// "credentials/kimi-code-env-0e4f99c69cc27850.json". Kimi names the file
// after the region it signed in to, so the folder is kept whole.
type accountLogin struct {
	Files map[string][]byte `json:"files"`
}

// credentialFile is the part of a Kimi credentials file that names and
// dates the login: OAuth tokens, both JWTs.
type credentialFile struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// tokenClaims are the claims of a Kimi token that name the user and say
// when it expires.
type tokenClaims struct {
	UserID  string  `json:"user_id"`
	Subject string  `json:"sub"`
	Expires float64 `json:"exp"`
}

// readLogin returns the login files hold: every file of the credentials
// folder. It returns an error wrapping adapter.ErrNotSignedIn when no file
// there holds a Kimi token.
func readLogin(files map[string][]byte) (json.RawMessage, error) {
	login := accountLogin{Files: map[string][]byte{}}
	signedIn := false
	for name, data := range files {
		if !inCredentials(name) {
			continue
		}
		login.Files[name] = data
		if _, ok := parseCredential(data); ok {
			signedIn = true
		}
	}
	if !signedIn {
		return nil, fmt.Errorf("%w: %s holds no Kimi Code login", adapter.ErrNotSignedIn, credentialsDir)
	}
	return json.Marshal(login)
}

// writeLogin returns files with login's credentials folder in place of the
// one they held: the folder holds exactly the login's files. It returns
// ErrNotKimiLogin for a login without a Kimi token.
func writeLogin(files map[string][]byte, encoded json.RawMessage) (map[string][]byte, error) {
	var login accountLogin
	if err := json.Unmarshal(encoded, &login); err != nil {
		return nil, ErrNotKimiLogin
	}
	written := map[string][]byte{}
	for name, data := range files {
		if !inCredentials(name) {
			written[name] = data
		}
	}
	signedIn := false
	for name, data := range login.Files {
		if !inCredentials(name) {
			return nil, ErrNotKimiLogin
		}
		written[name] = data
		if _, ok := parseCredential(data); ok {
			signedIn = true
		}
	}
	if !signedIn {
		return nil, ErrNotKimiLogin
	}
	return written, nil
}

// accountIdentity reads the Kimi user a login signs in as from its tokens'
// user_id claim, or their subject without one. It is empty when no token
// names a user.
func accountIdentity(encoded json.RawMessage) map[string]string {
	identity := map[string]string{}
	var login accountLogin
	if json.Unmarshal(encoded, &login) != nil {
		return identity
	}
	names := sortedNames(login.Files)
	if _, global := login.Files[globalLoginFile]; global {
		names = []string{globalLoginFile}
	}
	for _, name := range names {
		credential, ok := parseCredential(login.Files[name])
		if !ok {
			continue
		}
		for _, token := range []string{credential.AccessToken, credential.RefreshToken} {
			claims := parseToken(token)
			if user := strings.TrimSpace(claims.UserID); user != "" {
				identity["user"] = user
				return identity
			}
			if subject := strings.TrimSpace(claims.Subject); subject != "" {
				identity["user"] = subject
				return identity
			}
		}
	}
	return identity
}

// describeAccount reads the login in machine's home and reports whether it
// is usable: a credentials file with a refresh token that has not expired.
// Kimi has no headless command that checks a login, and the next run
// refreshes the access token with the refresh token. Kimi's tokens name no
// email or plan, so the profile is empty.
func describeAccount(ctx context.Context, machine adapter.Machine, now time.Time) (adapter.AccountProfile, error) {
	names, err := machine.Glob(ctx, path.Join(credentialsDir, "*"))
	if err != nil {
		return adapter.AccountProfile{}, fmt.Errorf("list the Kimi Code login: %w", err)
	}
	for _, name := range names {
		data, err := machine.ReadFile(ctx, name, 0)
		if err != nil {
			continue
		}
		credential, ok := parseCredential(data)
		if !ok {
			continue
		}
		expires := parseToken(credential.RefreshToken).Expires
		if expires == 0 || time.Unix(int64(expires), 0).After(now) {
			return adapter.AccountProfile{}, nil
		}
	}
	return adapter.AccountProfile{}, fmt.Errorf("%w: the Kimi Code login has expired or is missing; sign in again", adapter.ErrNotSignedIn)
}

// inCredentials reports whether name is a file directly inside the
// credentials folder.
func inCredentials(name string) bool {
	file, ok := strings.CutPrefix(name, credentialsDir+"/")
	return ok && file != "" && !strings.Contains(file, "/")
}

// parseCredential returns the tokens of a credentials file, and whether it
// holds a refresh or access token.
func parseCredential(data []byte) (credentialFile, bool) {
	var credential credentialFile
	if json.Unmarshal(data, &credential) != nil {
		return credentialFile{}, false
	}
	return credential, strings.TrimSpace(credential.RefreshToken) != "" || strings.TrimSpace(credential.AccessToken) != ""
}

// parseToken decodes the claims of a JWT without verifying it: identity
// only checks that a login still belongs to its saved account, and Kimi's
// server checks the token. A malformed token yields no claims.
func parseToken(token string) tokenClaims {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return tokenClaims{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return tokenClaims{}
	}
	var claims tokenClaims
	if json.Unmarshal(payload, &claims) != nil {
		return tokenClaims{}
	}
	return claims
}

// sortedNames returns the keys of files in order, so a login with several
// credentials files reads the same way every time.
func sortedNames(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
