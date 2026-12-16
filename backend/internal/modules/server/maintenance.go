package server

import "time"

// MaintenanceMarker is the file an infrastructure job keeps in the state
// folder while it owns the maintenance window: the job's process ID and when
// it started, in Unix seconds. the workspace upgrader (backend/cmd/infra) writes it while it
// recycles workspaces and removes it when it exits. The owner's process ID
// lets an interrupted job's marker expire, so it cannot leave Remote locked.
type MaintenanceMarker struct {
	PID       int   `json:"pid"`
	StartedAt int64 `json:"startedAt"`
}

// Held reports whether the marker still holds the maintenance window at now:
// it names an owner and a start time, started no later than now and at most
// MaintenanceMaxAge before it, and alive reports its owner running. Anything
// else fails open, so a killed job cannot block new runs indefinitely.
func (m MaintenanceMarker) Held(now time.Time, alive func(int) bool) bool {
	if m.PID <= 0 || m.StartedAt <= 0 {
		return false
	}
	age := now.Sub(time.Unix(m.StartedAt, 0))
	if age < 0 || age > MaintenanceMaxAge {
		return false
	}
	return alive(m.PID)
}
