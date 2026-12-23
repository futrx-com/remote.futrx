package service

// DeveloperStatus describes the server target and any archived applications awaiting a rebuild.
type DeveloperStatus struct {
	Enabled bool     `json:"enabled"`
	Target  string   `json:"target"`
	Legacy  []string `json:"legacy,omitempty"`
}
