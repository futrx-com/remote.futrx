package service

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usersettings"
)

// UpdateInput is a partial change to Settings. A nil field is left as it is, and
// so is every project that ProjectChats does not name.
type UpdateInput struct {
	Appearance   *usersettings.AppearanceUpdate         `json:"appearance,omitempty"`
	Chat         *usersettings.ChatUpdate               `json:"chat,omitempty"`
	ProjectChat  *usersettings.ChatUpdate               `json:"projectChat,omitempty"`
	ProjectChats map[project.ID]usersettings.ChatUpdate `json:"projectChats,omitempty"`
}

// DefaultSettings are the settings of a user who has never saved any.
func DefaultSettings() usersettings.Settings {
	return usersettings.Settings{
		Appearance:  usersettings.Appearance{Theme: usersettings.ThemeSystem},
		Chat:        defaultChat(),
		ProjectChat: defaultChat(),
	}
}

// KeyFromSession builds the key for a signed-in user.
func KeyFromSession(email, sub string) (usersettings.Key, error) {
	sub = strings.TrimSpace(sub)
	if sub != "" {
		return usersettings.Key(usersettings.SubjectKeyPrefix + sub), nil
	}

	email = strings.ToLower(strings.TrimSpace(email))
	if email != "" {
		return usersettings.Key(usersettings.EmailKeyPrefix + email), nil
	}

	return "", usersettings.ErrInvalidIdentity
}
