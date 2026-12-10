package service

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
)

// Settings are one user's preferences: how the app looks, and what new chats
// start with on the host (Chat) and inside a project (ProjectChat).
type Settings struct {
	Appearance  Appearance `json:"appearance"`
	Chat        Chat       `json:"chat"`
	ProjectChat Chat       `json:"projectChat"`
	UpdatedAt   int64      `json:"updatedAt,omitempty"`
}

// Appearance is how the app looks for the user.
type Appearance struct {
	Theme Theme `json:"theme"`
}

// Theme is the appearance theme: system, dark, or light.
type Theme string

// UpdateInput is a partial change to Settings. A nil field is left as it is.
type UpdateInput struct {
	Appearance  *AppearanceUpdate `json:"appearance,omitempty"`
	Chat        *ChatUpdate       `json:"chat,omitempty"`
	ProjectChat *ChatUpdate       `json:"projectChat,omitempty"`
}

// AppearanceUpdate is a partial change to Appearance.
type AppearanceUpdate struct {
	Theme *Theme `json:"theme,omitempty"`
}

// Key identifies whose settings these are: the session subject, or the
// lower-cased email when there is no subject, after its prefix.
type Key string

// DefaultSettings are the settings of a user who has never saved any.
func DefaultSettings() Settings {
	return Settings{
		Appearance:  Appearance{Theme: usersettings.ThemeSystem},
		Chat:        defaultChat(),
		ProjectChat: defaultChat(),
	}
}

// KeyFromSession builds the key for a signed-in user.
func KeyFromSession(email, sub string) (Key, error) {
	sub = strings.TrimSpace(sub)
	if sub != "" {
		return Key(usersettings.SubjectKeyPrefix + sub), nil
	}

	email = strings.ToLower(strings.TrimSpace(email))
	if email != "" {
		return Key(usersettings.EmailKeyPrefix + email), nil
	}

	return "", usersettings.ErrInvalidIdentity
}

// repaired returns the appearance with a theme that is no longer allowed
// replaced by the default one.
func (a Appearance) repaired(defaults Appearance) Appearance {
	a.Theme = Theme(strings.TrimSpace(string(a.Theme)))
	if !a.Theme.valid() {
		a.Theme = defaults.Theme
	}
	return a
}

// applied returns the appearance with the theme in update, if there is one,
// or ErrInvalidTheme when it is not allowed.
func (a Appearance) applied(update AppearanceUpdate) (Appearance, error) {
	if update.Theme == nil {
		return a, nil
	}
	theme := Theme(strings.TrimSpace(string(*update.Theme)))
	if !theme.valid() {
		return a, usersettings.ErrInvalidTheme
	}
	a.Theme = theme
	return a, nil
}

// valid reports whether the theme is system, dark, or light.
func (t Theme) valid() bool {
	return t == usersettings.ThemeSystem || t == usersettings.ThemeDark || t == usersettings.ThemeLight
}
