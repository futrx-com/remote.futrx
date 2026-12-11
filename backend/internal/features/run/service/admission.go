package service

import (
	"errors"
	"sync"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// projectAdmissions counts the active runs in each project. A setup repair
// holds its project exclusively: it starts only in an idle project, and no
// other run starts there until it ends.
type projectAdmissions struct {
	mu     sync.Mutex
	active map[chatservice.ProjectID]projectAdmission
}

// projectAdmission is one project's active runs.
type projectAdmission struct {
	count     int
	exclusive bool
}

// busy reports whether the project has an active run.
func (a *projectAdmissions) busy(id chatservice.ProjectID) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.active[id].count > 0
}

// admit reserves the chat's project for one run and returns the function
// that releases it. A chat outside any project needs no reservation, unless
// it is a setup repair, which always needs a project.
func (a *projectAdmissions) admit(meta chatservice.Meta) (func(), error) {
	if meta.ProjectID == "" {
		if meta.SetupRepair {
			return nil, errors.New("setup recovery requires a project")
		}
		return func() {}, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	active := a.active[meta.ProjectID]
	if active.exclusive {
		return nil, run.ErrSetupRepairRunning
	}
	if meta.SetupRepair && active.count > 0 {
		return nil, project.ErrProjectBusy
	}
	if a.active == nil {
		a.active = make(map[chatservice.ProjectID]projectAdmission)
	}
	active.count++
	active.exclusive = meta.SetupRepair
	a.active[meta.ProjectID] = active
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		active := a.active[meta.ProjectID]
		active.count--
		if active.count == 0 {
			delete(a.active, meta.ProjectID)
		} else {
			a.active[meta.ProjectID] = active
		}
	}, nil
}
