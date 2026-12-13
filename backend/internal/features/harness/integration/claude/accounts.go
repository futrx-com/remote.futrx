package claude

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// accountLogin is one saved account's login: its entries of
// .credentials.json, the subscription tokens and organization, and the
// oauthAccount profile .claude.json keeps.
type accountLogin struct {
	Credentials  map[string]json.RawMessage `json:"credentials"`
	OAuthAccount json.RawMessage            `json:"oauthAccount,omitempty"`
}

// accountCredentialKeys are the .credentials.json entries that belong to one
// subscription login. Other entries, such as MCP servers' OAuth tokens,
// stay with the home and survive an account switch.
func accountCredentialKeys() []string {
	return []string{oauthKey, organizationKey}
}

// readLogin returns the account's login files hold. It returns an error
// wrapping adapter.ErrNotSignedIn when .credentials.json is missing or holds
// no subscription tokens, and one saying which file is unreadable.
func readLogin(files map[string][]byte) (json.RawMessage, error) {
	credentials, err := jsonObject(files, credentialsFile)
	if err != nil {
		return nil, err
	}
	if len(credentials[oauthKey]) == 0 {
		return nil, fmt.Errorf("%w: %s holds no Claude subscription login", adapter.ErrNotSignedIn, credentialsFile)
	}
	login := accountLogin{Credentials: map[string]json.RawMessage{}}
	for _, key := range accountCredentialKeys() {
		if value, ok := credentials[key]; ok {
			login.Credentials[key] = value
		}
	}
	config, err := jsonObject(files, globalConfigFile)
	if err != nil {
		return nil, err
	}
	login.OAuthAccount = config[profileKey]
	return json.Marshal(login)
}

// writeLogin returns files with login's entries in place of the account
// they held, keeping every other entry: the subscription tokens and
// organization in .credentials.json, and the profile in .claude.json. It
// returns ErrNotSubscriptionLogin for a login without subscription tokens.
func writeLogin(files map[string][]byte, encoded json.RawMessage) (map[string][]byte, error) {
	var login accountLogin
	if err := json.Unmarshal(encoded, &login); err != nil || len(login.Credentials[oauthKey]) == 0 {
		return nil, ErrNotSubscriptionLogin
	}
	credentials, err := jsonObject(files, credentialsFile)
	if err != nil {
		return nil, err
	}
	for _, key := range accountCredentialKeys() {
		delete(credentials, key)
		if value, ok := login.Credentials[key]; ok {
			credentials[key] = value
		}
	}
	config, err := jsonObject(files, globalConfigFile)
	if err != nil {
		return nil, err
	}
	delete(config, profileKey)
	if len(login.OAuthAccount) > 0 {
		config[profileKey] = login.OAuthAccount
	}
	written := map[string][]byte{}
	for name, object := range map[string]map[string]json.RawMessage{credentialsFile: credentials, globalConfigFile: config} {
		data, err := json.MarshalIndent(object, "", "  ")
		if err != nil {
			return nil, err
		}
		written[name] = data
	}
	return written, nil
}

// accountIdentity reads the account a login signs in as from its
// oauthAccount profile: the stable account UUID, or the trimmed, lowercased
// email when the profile has no UUID. It is empty when the login records
// neither.
func accountIdentity(encoded json.RawMessage) map[string]string {
	identity := map[string]string{}
	var login accountLogin
	if json.Unmarshal(encoded, &login) != nil || len(login.OAuthAccount) == 0 {
		return identity
	}
	var profile struct {
		AccountUUID  string `json:"accountUuid"`
		EmailAddress string `json:"emailAddress"`
	}
	if json.Unmarshal(login.OAuthAccount, &profile) != nil {
		return identity
	}
	// The UUID is stable; the email can change, so it stands in only for a
	// profile without a UUID.
	if account := strings.TrimSpace(profile.AccountUUID); account != "" {
		identity["account"] = account
	} else if email := strings.ToLower(strings.TrimSpace(profile.EmailAddress)); email != "" {
		identity["email"] = email
	}
	return identity
}

// jsonObject returns the JSON object of the file name in files, keyed by
// top-level field: empty when the file is missing or holds null, and an
// error naming the file when it is not an object.
func jsonObject(files map[string][]byte, name string) (map[string]json.RawMessage, error) {
	object := map[string]json.RawMessage{}
	data, ok := files[name]
	if !ok {
		return object, nil
	}
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	if object == nil {
		object = map[string]json.RawMessage{}
	}
	return object, nil
}

// profileEmail returns the email address of an oauthAccount profile, or ""
// when it has none or cannot be read.
func profileEmail(profile json.RawMessage) string {
	var account struct {
		EmailAddress string `json:"emailAddress"`
	}
	if len(profile) == 0 || json.Unmarshal(profile, &account) != nil {
		return ""
	}
	return account.EmailAddress
}
