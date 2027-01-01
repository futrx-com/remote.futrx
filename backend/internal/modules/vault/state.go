package vault

import (
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// State records gateway settings, pending container updates and notice dismissals.
type State struct {
	// Server is what the addresses in the containers were made with.
	Server Server `json:"server"`
	// Refresh lists the projects whose .env file and container are still to be
	// updated.
	Refresh map[project.ID]Refresh `json:"refresh,omitempty"`

	// VariablesBefore is the first vault startup, in Unix seconds. Only
	// variables last set before then belong in the review notice.
	VariablesBefore int64 `json:"variablesBefore,omitempty"`
	// DismissedBy lists the users who closed the notice.
	DismissedBy []string `json:"reviewDismissedBy,omitempty"`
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

// ReviewProject links to a project's settings without listing its variables.
type ReviewProject struct {
	ProjectID project.ID `json:"projectId"`
	Name      string     `json:"name"`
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

// Forget removes everything about a deleted project.
func (s *State) Forget(id project.ID) {
	delete(s.Refresh, id)
}

// union returns the names in either list once, in order.
func union(a, b []string) []string {
	all := append(slices.Clone(a), b...)
	slices.Sort(all)
	return slices.Compact(all)
}
