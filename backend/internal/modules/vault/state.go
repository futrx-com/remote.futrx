package vault

import (
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// State is what the module remembers about itself: where its gateway is, which
// containers still have to hear of a change, and how far the one-time move of
// the secrets agents could read has come. It holds names, never values.
type State struct {
	// Server is what the addresses in the containers were made with.
	Server Server `json:"server"`
	// Refresh lists the projects whose .env file and container are still to be
	// updated.
	Refresh map[project.ID]Refresh `json:"refresh,omitempty"`

	// Planned is set once, when the secrets to move were picked. A secret
	// somebody later adds for agents to read stays where it was put.
	Planned bool `json:"planned"`
	// Pending lists the picked secrets, by project, until they are moved.
	Pending map[project.ID][]string `json:"pending,omitempty"`
	// Replace lists the moved secrets, by project, until each gets a new value.
	Replace map[project.ID][]string `json:"replace,omitempty"`
	// DismissedBy lists the users who closed the notice about them.
	DismissedBy []string `json:"dismissedBy,omitempty"`
}

// Refresh is what is left to do for one project's variables.
type Refresh struct {
	// Stale names the variables to remove.
	Stale []string `json:"stale,omitempty"`
	// Changes counts what it was asked for, so that an update only settles
	// the changes it has seen.
	Changes int `json:"changes"`
}

// Server is what an address of the gateway depends on.
type Server struct {
	GatewayURL string `json:"gatewayUrl"`
	// KeyFile is where the encryption key is.
	KeyFile string `json:"keyFile"`
	// KeyID tells one key from another without revealing it. It is empty
	// while there is none.
	KeyID string `json:"keyId,omitempty"`
}

// ReplaceNotice tells a user which secrets of one project to replace.
type ReplaceNotice struct {
	ProjectID project.ID `json:"projectId"`
	Name      string     `json:"name"`
	Keys      []string   `json:"keys"`
}

// SetServer records where the gateway is now and reports whether addresses
// made before no longer work.
func (s *State) SetServer(server Server) bool {
	before := s.Server
	if server.KeyID == "" {
		// A key that comes back is still the one the containers know.
		server.KeyID = before.KeyID
	}
	s.Server = server
	return before.GatewayURL != "" && before.GatewayURL != server.GatewayURL ||
		before.KeyID != "" && before.KeyID != server.KeyID
}

// Postpone records that a project's variables are still to be updated and
// the stale ones among them removed.
func (s *State) Postpone(id project.ID, stale []string) {
	if s.Refresh == nil {
		s.Refresh = map[project.ID]Refresh{}
	}
	left := s.Refresh[id]
	s.Refresh[id] = Refresh{Stale: union(left.Stale, stale), Changes: left.Changes + 1}
}

// Refreshed records that a project's variables were updated, for everything
// that seen counted.
func (s *State) Refreshed(id project.ID, seen Refresh) {
	if s.Refresh[id].Changes == seen.Changes {
		delete(s.Refresh, id)
	}
}

// Moved records that keys of a project were moved with the value they had.
// Whoever closed the notice before has not seen these, so it opens again.
func (s *State) Moved(id project.ID, keys []string) {
	if slices.ContainsFunc(keys, func(key string) bool { return !slices.Contains(s.Replace[id], key) }) {
		s.DismissedBy = nil
	}
	if s.Replace == nil {
		s.Replace = map[project.ID][]string{}
	}
	s.Replace[id] = union(s.Replace[id], keys)
}

// Replaced records that key of a project no longer has the value agents saw.
func (s *State) Replaced(id project.ID, key string) {
	left := slices.DeleteFunc(slices.Clone(s.Replace[id]), func(moved string) bool { return moved == key })
	if len(left) == 0 {
		delete(s.Replace, id)
		return
	}
	s.Replace[id] = left
}

// Forget removes everything about a deleted project.
func (s *State) Forget(id project.ID) {
	delete(s.Refresh, id)
	delete(s.Pending, id)
	delete(s.Replace, id)
}

// union returns the names in either list once, in order.
func union(a, b []string) []string {
	all := append(slices.Clone(a), b...)
	slices.Sort(all)
	return slices.Compact(all)
}
