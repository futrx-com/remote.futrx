package service

// Status is what an administrator sees of the update flow: the running
// version, the last check against origin, and the most recent apply run.
type Status struct {
	CurrentVersion string       `json:"currentVersion"`
	LastCheck      *CheckResult `json:"lastCheck,omitempty"`
	Run            *RunStatus   `json:"run,omitempty"`
}

// CheckResult is the outcome of one tag lookup against origin.
type CheckResult struct {
	CheckedAt       int64      `json:"checkedAt"`
	LatestTag       string     `json:"latestTag,omitempty"`
	UpdateAvailable bool       `json:"updateAvailable"`
	UpdateKind      UpdateKind `json:"updateKind,omitempty"`
	Error           string     `json:"error,omitempty"`
}
