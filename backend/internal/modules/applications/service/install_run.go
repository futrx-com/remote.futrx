package service

import (
	"context"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// InstallRun is the latest attempt for an application in a particular scope.
// It never contains install inputs or resolved credentials.
type InstallRun struct {
	ID            string             `json:"id"`
	ApplicationID string             `json:"applicationId"`
	Scope         applications.Scope `json:"scope"`
	ProjectID     string             `json:"projectId,omitempty"`
	State         string             `json:"state"`
	Error         string             `json:"error,omitempty"`
	Log           string             `json:"log,omitempty"`
	Progress      InstallProgress    `json:"progress"`
}

// installRunKey names the latest install attempt of one application in one
// scope.
type installRunKey struct {
	scope        applications.Scope
	project, app string
}

// installRuns runs observed installs in the background, one per application
// per scope, and keeps the latest attempt of each for the caller to follow.
type installRuns struct {
	mu        sync.Mutex
	ctx       context.Context
	runs      map[installRunKey]*observedInstall
	inventory *inventory
	installs  *provisioner
}

// observedInstall is one background install: its state, its progress, and
// its redacted log.
type observedInstall struct {
	mu  sync.Mutex
	run InstallRun
	log installLog
}

// start validates req and starts installing it in the background.
func (m *installRuns) start(ctx context.Context, req InstallRequest) (InstallRun, error) {
	application, ok := m.inventory.registry.Get(req.ApplicationID)
	if !ok {
		return InstallRun{}, applications.ErrUnknownApplication
	}
	if err := m.inventory.blocks.check(application); err != nil {
		return InstallRun{}, err
	}
	if !req.Scope.Valid() || !application.SupportsScope(req.Scope) {
		return InstallRun{}, applications.ErrScope
	}
	if req.Scope == applications.ScopeProject && req.ProjectID == "" {
		return InstallRun{}, applications.ErrProjectneeded
	}
	if req.ExternalPort < 0 || req.ExternalPort > 65535 {
		return InstallRun{}, applications.ErrPortRange
	}
	if _, err := resolveEnv(application, req.Env); err != nil {
		return InstallRun{}, err
	}
	if err := ctx.Err(); err != nil {
		return InstallRun{}, err
	}
	// Do not let a caller mutate values after the worker takes ownership.
	env := make(map[string]string, len(req.Env))
	for key, value := range req.Env {
		env[key] = value
	}
	req.Env = env
	key := installRunKey{req.Scope, req.ProjectID, req.ApplicationID}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runs == nil {
		m.runs = make(map[installRunKey]*observedInstall)
	}
	if previous := m.runs[key]; previous != nil {
		if snapshot := previous.snapshot(); snapshot.State == "running" {
			return snapshot, applications.ErrInstallInProgress
		}
	} else {
		instances, err := m.inventory.store.ListAll(ctx)
		if err != nil {
			return InstallRun{}, err
		}
		if err := m.recoverInterrupted(ctx, instances, req.Scope, req.ProjectID, req.ApplicationID); err != nil {
			return InstallRun{}, err
		}
	}
	if !(req.Scope == applications.ScopeGlobal && application.GloballyInstalledInsideContainers) {
		existing, found, err := m.inventory.instanceOfApplication(ctx, req.Scope, req.ProjectID, req.ApplicationID)
		if err != nil {
			return InstallRun{}, err
		}
		if found && existing.Status == applications.StatusInstalling {
			return InstallRun{}, applications.ErrInstallInProgress
		}
		if found && existing.Status != applications.StatusError {
			return InstallRun{}, applications.ErrAlreadyInstalled
		}
	}
	workerCtx := m.ctx
	if workerCtx == nil {
		workerCtx = context.Background()
	}
	if err := workerCtx.Err(); err != nil {
		return InstallRun{}, err
	}
	run := &observedInstall{
		run: InstallRun{ID: newInstanceID(), ApplicationID: req.ApplicationID, Scope: req.Scope,
			ProjectID: req.ProjectID, State: "running",
			Progress: InstallProgress{Phase: "preparing", Message: "Preparing installation"}},
	}
	run.log.protect(application, req.Env)
	m.runs[key] = run
	initial := run.snapshot()
	go func() {
		_, err := m.installs.install(context.WithValue(workerCtx, installObserverKey{}, run), req)
		run.finish(err)
	}()
	return initial, nil
}

// list returns live attempts. After a restart, existing instance
// records make interrupted work retryable; the old live log is discarded.
func (m *installRuns) list(ctx context.Context, scope applications.Scope, project string) ([]InstallRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	instances, err := m.inventory.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	runs := []InstallRun{}
	for _, application := range m.inventory.registry.List() {
		if run := m.runs[installRunKey{scope, project, application.ID}]; run != nil {
			runs = append(runs, run.snapshot())
		} else if err := m.recoverInterrupted(ctx, instances, scope, project, application.ID); err != nil {
			return nil, err
		}
	}
	return runs, nil
}

// recoverInterrupted marks an install a server restart interrupted as
// failed, so it can be retried.
func (m *installRuns) recoverInterrupted(ctx context.Context, instances []applications.Instance, scope applications.Scope, project, app string) error {
	application, _ := m.inventory.registry.Get(app)
	for _, inst := range instances {
		matches := inst.Scope == scope && inst.ProjectID == project
		if scope == applications.ScopeGlobal && application.GloballyInstalledInsideContainers {
			matches = inst.Scope == applications.ScopeProject
		}
		if matches && inst.ApplicationID == app && inst.Status == applications.StatusInstalling {
			unlock, acquired := m.inventory.locks.tryLock(inst.ID)
			if !acquired {
				continue
			}
			// An active synchronous install also holds this lock. Re-read after
			// acquiring it in case that install completed during the list read.
			current, found, err := m.inventory.store.Get(ctx, inst.ID)
			if err == nil && found && current.Status == applications.StatusInstalling {
				err = m.inventory.saveStatus(ctx, &current, applications.StatusError, "Installation interrupted by a server restart. Retry to try again.")
			}
			unlock()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// snapshot returns the run with its current log.
func (r *observedInstall) snapshot() InstallRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	run := r.run
	run.Log = r.log.snapshot()
	return run
}

// progress records a phase change in the run and its log.
func (r *observedInstall) progress(progress InstallProgress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run.State != "running" {
		return
	}
	if progress.Total == 0 {
		progress.CurrentItem, progress.Completed, progress.Total = r.run.Progress.CurrentItem, r.run.Progress.Completed, r.run.Progress.Total
	}
	r.run.Progress = progress
	r.log.finish()
	r.log.write("\n" + progress.Message + "\n")
}

// protect redacts application's secret inputs from the log.
func (r *observedInstall) protect(application Application, env map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.log.protect(application, env)
}

// redact returns text with every protected secret masked.
func (r *observedInstall) redact(text string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.log.redact(text)
}

// Write appends install output to the log while the run is running.
func (r *observedInstall) Write(data []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run.State != "running" {
		return len(data), nil
	}
	r.log.write(string(data))
	return len(data), nil
}

// finish records how the install ended.
func (r *observedInstall) finish(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.run.State = "succeeded"
	r.log.finish()
	if err != nil {
		r.run.State = "failed"
		r.run.Error = r.log.redact(err.Error())
		r.log.write("\nInstallation stopped: " + err.Error() + "\n")
	} else {
		r.run.Progress.Phase, r.run.Progress.Message = "complete", "Application installed"
		r.log.write("\nApplication installed\n")
	}
	r.log.finish()
}
