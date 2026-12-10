// Package usersettings holds the constants and sentinel errors of the
// usersettings feature. Every layer of the feature imports it.
package usersettings

// Route is the path of the feature's HTTP API.
const Route = "/api/me/settings"

// MaxUpdateBytes is the largest PATCH body the API reads.
const MaxUpdateBytes = 64 << 10

// StorageDir is the folder in DATA_DIR that holds one settings file per user.
const StorageDir = "user-settings"

// Settings files and their folder are readable only by the service.
const (
	DirMode  = 0o700
	FileMode = 0o600
)

// A settings key is one of these prefixes followed by the session subject or
// the lower-cased email.
const (
	SubjectKeyPrefix = "sub:"
	EmailKeyPrefix   = "email:"
)

const (
	ThemeSystem = "system"
	ThemeDark   = "dark"
	ThemeLight  = "light"
)

const (
	ChatModeDefault = "default"
	ChatModePlan    = "plan"
)

// Providers define their own reasoning efforts and service tiers, so only the
// empty value, which lets the provider choose, has a name here.
const (
	ReasoningEffortAuto = ""
	ServiceTierAuto     = ""
)
