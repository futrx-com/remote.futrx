package usersettings

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// Settings are one user's preferences: how the app looks, and what new chats
// start with on the host (Chat) and inside a project. ProjectChats holds the
// last choice made in each project, and ProjectChat the last one made in any,
// which projects without their own start with.
type Settings struct {
	Appearance   Appearance          `json:"appearance"`
	Chat         Chat                `json:"chat"`
	ProjectChat  Chat                `json:"projectChat"`
	ProjectChats map[project.ID]Chat `json:"projectChats,omitempty"`
	UpdatedAt    int64               `json:"updatedAt,omitempty"`
}

// Appearance is how the app looks for the user.
type Appearance struct {
	Theme Theme `json:"theme"`
}

// Theme is the appearance theme: system, dark, or light.
type Theme string

// AppearanceUpdate is a partial change to Appearance.
type AppearanceUpdate struct {
	Theme *Theme `json:"theme,omitempty"`
}

// Key identifies whose settings these are: the session subject, or the
// lower-cased email when there is no subject, after its prefix.
type Key string

// Repaired returns the appearance with a theme that is no longer allowed
// replaced by the default one.
func (a Appearance) Repaired(defaults Appearance) Appearance {
	a.Theme = Theme(strings.TrimSpace(string(a.Theme)))
	if !a.Theme.valid() {
		a.Theme = defaults.Theme
	}
	return a
}

// Applied returns the appearance with the theme in update, if there is one,
// or ErrInvalidTheme when it is not allowed.
func (a Appearance) Applied(update AppearanceUpdate) (Appearance, error) {
	if update.Theme == nil {
		return a, nil
	}
	theme := Theme(strings.TrimSpace(string(*update.Theme)))
	if !theme.valid() {
		return a, ErrInvalidTheme
	}
	a.Theme = theme
	return a, nil
}

// valid reports whether the theme is system, dark, or light.
func (t Theme) valid() bool {
	return t == ThemeSystem || t == ThemeDark || t == ThemeLight
}
