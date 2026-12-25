package vault

import (
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// MovedSecrets records the one-time move of the secrets agents could read
// into the vault, and which of them still have the value agents saw.
type MovedSecrets struct {
	// Done is set once, so a secret somebody later adds for agents to read
	// stays where it was put.
	Done bool `json:"done"`
	// Replace lists the moved secrets, by project, until each gets a new value.
	Replace map[project.ID][]string `json:"replace"`
	// DismissedBy lists the users who closed the notice.
	DismissedBy []string `json:"dismissedBy"`
}

// ReplaceNotice tells a user which secrets of one project to replace.
type ReplaceNotice struct {
	ProjectID project.ID `json:"projectId"`
	Name      string     `json:"name"`
	Keys      []string   `json:"keys"`
}

// Add records that keys of a project were moved with the value they had.
func (m *MovedSecrets) Add(id project.ID, keys []string) {
	if m.Replace == nil {
		m.Replace = map[project.ID][]string{}
	}
	all := append(slices.Clone(m.Replace[id]), keys...)
	slices.Sort(all)
	m.Replace[id] = slices.Compact(all)
}

// Remove records that key of a project no longer has the value agents saw. An
// empty key means every secret of the project.
func (m *MovedSecrets) Remove(id project.ID, key string) {
	left := slices.DeleteFunc(slices.Clone(m.Replace[id]), func(moved string) bool { return key == "" || moved == key })
	if len(left) == 0 {
		delete(m.Replace, id)
		return
	}
	m.Replace[id] = left
}
