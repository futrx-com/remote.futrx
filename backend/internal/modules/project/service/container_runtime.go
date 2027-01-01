package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// containerRuntime owns project container transitions and setup repair. Every
// path that can change the run state shares its per-project lock.
type containerRuntime struct {
	lifecycleCtx       context.Context
	repo               Repository
	secrets            *secretStore
	containerLifecycle ContainerLifecycle
	containerInspector ContainerInspector
	containerNetwork   ContainerNetwork
	containerProbe     ContainerProbe
	containerListeners ContainerListeners
	containerSetup     ContainerSetup
	// runState serializes container run-state transitions per project so a
	// container deleted out-of-band (e.g. a workspace recycle onto a new base
	// image) is relaunched exactly once even under concurrent prompts. It also
	// keeps an explicit stop, restart, or delete from racing an agent-triggered
	// recovery. Different projects remain independent.
	runState     keyedMutex
	applications ApplicationRecovery
	sockets      WorkspaceSockets
}

// WorkspaceSockets publishes local endpoints only in running workspaces.
// Both arguments to Ready come from the host project record.
type WorkspaceSockets interface {
	Ready(projectID, cwd string)
	Stop(projectID string)
}

// SetWorkspaceSockets attaches the listener manager before reconciliation.
func (s *containerRuntime) SetWorkspaceSockets(sockets WorkspaceSockets) {
	s.sockets = sockets
}

// WithLifecycleContext binds project startup and application recovery to the
// server lifetime. Independent callers of New default to a background context.
func WithLifecycleContext(ctx context.Context) Option {
	return func(s *Service) { s.lifecycleCtx = ctx }
}

// waitForLifecycle admits work only for a live waiter. Once admitted the
// worker owns the project lock until it finishes, even if the caller leaves.
func (s *containerRuntime) waitForLifecycle(ctx context.Context, id project.ID, work func() (project.Meta, error)) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	unlock, err := s.runState.lockContext(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	if err := ctx.Err(); err != nil {
		unlock()
		return project.Meta{}, err
	}
	if err := s.lifecycleCtx.Err(); err != nil {
		unlock()
		return project.Meta{}, err
	}
	var meta project.Meta
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer unlock()
		meta, err = work()
	}()
	select {
	case <-ctx.Done():
		return project.Meta{}, ctx.Err()
	case <-done:
		if ctx.Err() != nil {
			return project.Meta{}, ctx.Err()
		}
		return meta, err
	}
}

// SetApplicationRecovery connects the application service once both services exist.
func (s *containerRuntime) SetApplicationRecovery(apps ApplicationRecovery) {
	s.applications = apps
}

// ready records successful container setup before notifying applications.
// A routine request for an already running project needs no new check.
func (s *containerRuntime) ready(ctx context.Context, id project.ID, replaced bool) (project.Meta, error) {
	meta, err := s.setSetupComplete(ctx, id)
	if err == nil && s.containerLifecycle != nil && s.applications != nil {
		s.applications.ProjectReady(s.lifecycleCtx, string(id), replaced)
	}
	return meta, err
}

// stopping drains application work before altering a container or its root.
func (s *containerRuntime) stopping(id project.ID) {
	if s.sockets != nil {
		s.sockets.Stop(string(id))
	}
	if s.applications != nil {
		s.applications.ProjectStopping(string(id))
	}
}

// ReadyForApplicationUpgrade checks both setup and the actual container
// without starting a project or executing its workspace setup script.
func (s *containerRuntime) ReadyForApplicationUpgrade(ctx context.Context, id project.ID) (bool, error) {
	if !project.ValidID(id) {
		return false, project.ErrInvalidID
	}
	unlock, err := s.runState.lockContext(ctx, id)
	if err != nil {
		return false, err
	}
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return false, err
	}
	if m.NeedsSetupRepair() {
		return false, project.ErrSetupFailed
	}
	if m.Status != project.StatusRunning || s.containerLifecycle == nil {
		return false, nil
	}
	state, err := s.containerLifecycle.State(ctx, m.ContainerName)
	return state == project.ContainerStateRunning, err
}

// ClaimSetupRepair records admission before an agent can run. There is one
// automatic attempt per failed container setup; explicit Start still retries
// setup, and a later container replacement starts a new recovery opportunity.
func (s *containerRuntime) ClaimSetupRepair(ctx context.Context, id project.ID, chatID string) (bool, error) {
	if !project.ValidID(id) {
		return false, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	claimed := false
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return false, err
	}
	if s.containerLifecycle == nil {
		return false, nil
	}
	state, err := s.containerLifecycle.State(ctx, meta.ContainerName)
	if err != nil {
		return false, err
	}
	if state != project.ContainerStateRunning {
		return false, nil
	}
	busy, err := s.containerLifecycle.Busy(ctx, meta.ContainerName)
	if err != nil || busy {
		return false, err
	}
	_, err = s.repo.Update(ctx, id, func(m *project.Meta) {
		if m.NeedsSetupRepair() && (m.SetupRepair == nil || m.SetupRepair.State == "blocked") {
			m.SetupRepair = &project.SetupRepair{ChatID: chatID, State: "running"}
			claimed = true
		}
	})
	return claimed && err == nil, err
}

// SetSetupRepair updates repair progress while preserving a newer repair's state.
func (s *containerRuntime) SetSetupRepair(ctx context.Context, id project.ID, repair *project.SetupRepair) error {
	if !project.ValidID(id) {
		return project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	_, err := s.repo.Update(ctx, id, func(m *project.Meta) {
		if repair == nil {
			if m.SetupRepair != nil && m.SetupRepair.State == "running" {
				m.SetupRepair = nil
			}
			return
		}
		// A fleet scan or completed run can outlive a manual recovery or a
		// newer claim. Never replace that newer state with stale progress.
		if repair.State == "blocked" {
			if !m.NeedsSetupRepair() || (m.SetupRepair != nil && m.SetupRepair.State != "blocked") {
				return
			}
		} else if m.SetupRepair == nil || m.SetupRepair.ChatID != repair.ChatID || m.SetupRepair.State != "running" {
			return
		}
		copy := *repair
		m.SetupRepair = &copy
	})
	return err
}

// VerifySetup verifies the repaired workspace before announcing readiness.
// A canceled repair cannot publish success or trigger application recovery.
func (s *containerRuntime) VerifySetup(ctx context.Context, id project.ID) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	unlock, err := s.runState.lockContext(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return project.Meta{}, err
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	if s.containerLifecycle == nil {
		return project.Meta{}, errors.New("container lifecycle unavailable")
	}
	state, err := s.containerLifecycle.State(ctx, m.ContainerName)
	if err != nil {
		return project.Meta{}, err
	}
	if state != project.ContainerStateRunning {
		return project.Meta{}, fmt.Errorf("cannot verify setup in a %s container", state)
	}
	verifier, ok := s.containerSetup.(ContainerSetupVerifier)
	if !ok {
		return project.Meta{}, errors.New("setup verification unavailable")
	}
	environment, err := s.secrets.setupEnvironment(ctx, id)
	if err != nil {
		return project.Meta{}, fmt.Errorf("load project setup environment: %w", err)
	}
	if err := verifier.Verify(ctx, m.ContainerName, environment); err != nil {
		if ctx.Err() != nil {
			return m, err
		}
		return s.setStartError(ctx, id, err)
	}
	if err := ctx.Err(); err != nil {
		return m, err
	}
	state, err = s.containerLifecycle.State(ctx, m.ContainerName)
	if err != nil {
		return project.Meta{}, err
	}
	if state != project.ContainerStateRunning {
		if err := ctx.Err(); err != nil {
			return m, err
		}
		return s.setStartError(ctx, id, errors.New("container stopped during setup verification"))
	}
	if err := ctx.Err(); err != nil {
		return m, err
	}
	return s.ready(ctx, id, true)
}

// setSetupComplete records successful setup and completes an active repair.
func (s *containerRuntime) setSetupComplete(ctx context.Context, id project.ID) (project.Meta, error) {
	meta, err := s.repo.Update(ctx, id, func(m *project.Meta) {
		m.Status, m.ErrorMsg = project.StatusRunning, ""
		m.SetupFailed = false
		if m.SetupRepair != nil {
			m.SetupRepair = &project.SetupRepair{ChatID: m.SetupRepair.ChatID, State: "succeeded", Message: "Project setup was repaired and verified."}
		}
	})
	if err == nil && s.sockets != nil {
		s.sockets.Ready(string(id), meta.Cwd)
	}
	return meta, err
}

// setContainerLimits validates overrides, applies them to the runtime, and persists them.
func (s *containerRuntime) setContainerLimits(ctx context.Context, id project.ID, limits project.ContainerLimits) (ContainerInspect, error) {
	if !project.ValidID(id) {
		return ContainerInspect{}, project.ErrInvalidID
	}
	normalized, err := limits.Normalized()
	if err != nil {
		return ContainerInspect{}, err
	}
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return ContainerInspect{}, err
	}

	if s.containerLifecycle != nil && meta.ContainerName != "" {
		state, stateErr := s.containerLifecycle.State(ctx, meta.ContainerName)
		if stateErr != nil {
			return ContainerInspect{}, stateErr
		}
		if state != project.ContainerStateMissing {
			if err := s.containerLifecycle.SetResourceLimits(ctx, meta.ContainerName, normalized); err != nil {
				return ContainerInspect{}, err
			}
		}
	}

	meta, err = s.repo.Update(ctx, id, func(project *project.Meta) {
		if limitsEmpty(normalized) {
			project.ResourceLimits = nil
			return
		}
		copy := normalized
		project.ResourceLimits = &copy
	})
	if err != nil {
		return ContainerInspect{}, err
	}
	if s.containerInspector == nil || meta.ContainerName == "" {
		return ContainerInspect{Name: meta.ContainerName, LimitOverrides: meta.ResourceLimits}, nil
	}
	info, err := s.containerInspector.Inspect(ctx, meta.ContainerName)
	if err != nil {
		// The mutation and persistence already succeeded. Keep the response
		// successful even when the follow-up best-effort snapshot is unavailable.
		return ContainerInspect{Name: meta.ContainerName, LimitOverrides: meta.ResourceLimits}, nil
	}
	info.LimitOverrides = meta.ResourceLimits
	return info, nil
}

// startLocked converges one project to RUNNING while the caller owns its
// run-state lock. Restart uses this directly for a missing instance to avoid
// recursively acquiring the same non-reentrant mutex. The bool reports whether
// the container was not already running, which is what makes a start worth
// auditing.
func (s *containerRuntime) startLocked(ctx context.Context, id project.ID) (project.Meta, bool, error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Meta{}, false, err
	}
	converged := true
	replaced := false
	if s.containerLifecycle != nil {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			meta, startErr := s.setStartError(ctx, id, err)
			return meta, converged, startErr
		}
		converged = state != project.ContainerStateRunning
		replaced = state == project.ContainerStateMissing
		if replaced {
			s.stopping(id)
		}
		if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
			meta, startErr := s.setStartError(ctx, id, err)
			return meta, converged, startErr
		}
		if state == project.ContainerStateMissing {
			if syncErr := s.secrets.fill(ctx, m); syncErr != nil {
				log.Printf("projects: sync env to %s after ensure: %v", m.ContainerName, syncErr)
			}
		}
		if err := s.ensureUserSetup(ctx, m); err != nil {
			meta, startErr := s.setStartError(ctx, id, err)
			return meta, converged, startErr
		}
	}
	if !converged && m.Status != project.StatusError {
		meta, err := s.setSetupComplete(ctx, id)
		return meta, false, err
	}
	// Failed setup may have deferred restoration after a root replacement.
	meta, err := s.ready(ctx, id, replaced || m.NeedsSetupRepair())
	return meta, converged, err
}

// upgrade refreshes the project container subject to its busy-state policy.
func (s *containerRuntime) upgrade(ctx context.Context, id project.ID, includeBusy bool) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	if s.containerLifecycle == nil {
		return m, nil
	}
	state, err := s.containerLifecycle.State(ctx, m.ContainerName)
	if err != nil {
		return s.setStartError(ctx, id, err)
	}
	if state != project.ContainerStateMissing {
		busy, err := s.containerLifecycle.Busy(ctx, m.ContainerName)
		if err != nil {
			return s.setStartError(ctx, id, err)
		}
		if busy && !includeBusy {
			return m, project.ErrProjectBusy
		}
		s.stopping(id)
		if busy {
			if err := s.containerLifecycle.Stop(ctx, m.ContainerName); err != nil {
				return s.setStartError(ctx, id, err)
			}
		}
		if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
			return s.setStartError(ctx, id, err)
		}
		if err := s.containerLifecycle.Delete(ctx, m.ContainerName); err != nil {
			return s.setStartError(ctx, id, err)
		}
	} else {
		s.stopping(id)
	}
	if _, err := s.repo.Update(ctx, id, func(m *project.Meta) { m.SetupRepair = nil }); err != nil {
		return project.Meta{}, err
	}
	if err := s.containerLifecycle.Ensure(ctx, m); err != nil {
		return s.setStartError(ctx, id, err)
	}
	if syncErr := s.secrets.fill(ctx, m); syncErr != nil {
		log.Printf("projects: sync env to %s after upgrade: %v", m.ContainerName, syncErr)
	}
	if err := s.ensureUserSetup(ctx, m); err != nil {
		return s.setStartError(ctx, id, err)
	}
	return s.ready(ctx, id, true)
}

// ensureUserSetup runs configured setup with the project's current environment.
func (s *containerRuntime) ensureUserSetup(ctx context.Context, m project.Meta) error {
	if s.containerSetup == nil {
		return nil
	}
	environment, err := s.secrets.setupEnvironment(ctx, m.ID)
	if err != nil {
		return fmt.Errorf("load project setup environment: %w", err)
	}
	return s.containerSetup.Ensure(ctx, m.ContainerName, environment)
}

// setStartError keeps the persisted project status useful for the UI while
// returning the operational failure to callers. StartForHarness only bypasses a
// confirmed script failure after checking the container is running; failed
// container preparation must still stop CLI provisioning.
func (s *containerRuntime) setStartError(ctx context.Context, id project.ID, cause error) (project.Meta, error) {
	m, statusErr := s.repo.Update(ctx, id, func(m *project.Meta) {
		m.Status, m.ErrorMsg = project.StatusError, cause.Error()
		m.SetupFailed = errors.Is(cause, project.ErrSetupFailed)
		if m.SetupFailed && m.SetupRepair != nil && m.SetupRepair.State == "succeeded" {
			m.SetupRepair = nil
		}
	})
	if statusErr != nil {
		return project.Meta{}, errors.Join(cause, statusErr)
	}
	return m, cause
}

// stop serializes the stop operation with other project lifecycle transitions.
func (s *containerRuntime) stop(ctx context.Context, id project.ID) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	if s.containerLifecycle != nil {
		s.stopping(id)
		if err := s.containerLifecycle.Stop(ctx, m.ContainerName); err != nil {
			return s.repo.SetStatus(ctx, id, project.StatusError, err.Error())
		}
	}
	return s.repo.SetStatus(ctx, id, project.StatusStopped, "")
}

// restart serializes the restart and records the resulting project state.
func (s *containerRuntime) restart(ctx context.Context, id project.ID) (project.Meta, error) {
	if !project.ValidID(id) {
		return project.Meta{}, project.ErrInvalidID
	}
	unlock := s.runState.lock(id)
	defer unlock()
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	if s.containerLifecycle != nil {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			return s.repo.SetStatus(ctx, id, project.StatusError, err.Error())
		}
		if state == project.ContainerStateMissing {
			meta, _, startErr := s.startLocked(ctx, id)
			return meta, startErr
		}
		s.stopping(id)
		if err := s.containerLifecycle.Restart(ctx, m.ContainerName); err != nil {
			return s.repo.SetStatus(ctx, id, project.StatusError, err.Error())
		}
		if err := s.ensureUserSetup(ctx, m); err != nil {
			return s.setStartError(ctx, id, err)
		}
	}
	return s.ready(ctx, id, m.NeedsSetupRepair())
}

// InspectContainer returns diagnostics from the project's container.
func (s *containerRuntime) InspectContainer(ctx context.Context, id project.ID) (ContainerInspect, error) {
	if !project.ValidID(id) {
		return ContainerInspect{}, project.ErrInvalidID
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return ContainerInspect{}, err
	}
	if s.containerInspector == nil || m.ContainerName == "" {
		return ContainerInspect{Name: m.ContainerName, LimitOverrides: m.ResourceLimits}, nil
	}
	info, err := s.containerInspector.Inspect(ctx, m.ContainerName)
	if err != nil {
		return ContainerInspect{}, err
	}
	info.LimitOverrides = m.ResourceLimits
	return info, nil
}

// repairNetwork requests network repair and returns refreshed diagnostics.
func (s *containerRuntime) repairNetwork(ctx context.Context, id project.ID) (ContainerInspect, error) {
	if !project.ValidID(id) {
		return ContainerInspect{}, project.ErrInvalidID
	}
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return ContainerInspect{}, err
	}
	if s.containerNetwork == nil || s.containerInspector == nil || m.ContainerName == "" {
		return ContainerInspect{Name: m.ContainerName, LimitOverrides: m.ResourceLimits}, nil
	}
	if err := s.containerNetwork.Repair(ctx, m.ContainerName); err != nil {
		return ContainerInspect{}, err
	}
	info, err := s.containerInspector.Inspect(ctx, m.ContainerName)
	for i := 0; i < 5 && err == nil && !hasIPv4(info); i++ {
		select {
		case <-ctx.Done():
			info.LimitOverrides = m.ResourceLimits
			return info, err
		case <-time.After(time.Second):
		}
		info, err = s.containerInspector.Inspect(ctx, m.ContainerName)
	}
	info.LimitOverrides = m.ResourceLimits
	return info, err
}

// Reconcile reconciles recorded project status with the container runtime.
func (s *containerRuntime) Reconcile(ctx context.Context) error {
	if s.containerLifecycle == nil || !s.containerLifecycle.Available() {
		return nil
	}
	metas, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	converged := 0
	for _, m := range metas {
		state, err := s.containerLifecycle.State(ctx, m.ContainerName)
		if err != nil {
			continue
		}
		want := statusForContainerState(state)
		// A running container does not prove that project setup succeeded.
		// Keep its actionable failure until a successful Start/Restart clears it.
		if want != m.Status && !(want == project.StatusRunning && m.Status == project.StatusError) {
			if _, err := s.repo.SetStatus(ctx, m.ID, want, ""); err != nil {
				log.Printf("projects: reconcile %s: %v", m.ID, err)
			}
		}
		// Only check live workspaces at server startup. Never wake an idle
		// container or bypass a failed setup to bring an application up.
		if want == project.StatusRunning && m.Status != project.StatusError {
			if s.sockets != nil {
				s.sockets.Ready(string(m.ID), m.Cwd)
			}
			if s.applications != nil {
				s.applications.ProjectReady(s.lifecycleCtx, string(m.ID), false)
			}
		} else if s.sockets != nil {
			s.sockets.Stop(string(m.ID))
		}
		// Converge the resource envelope on every existing container so a
		// deploy (backend restart) alone brings the whole fleet to the
		// pinned limits — no per-project action needed on any box.
		if state != project.ContainerStateMissing {
			if err := s.containerLifecycle.EnsureResources(ctx, m.ContainerName); err != nil {
				log.Printf("projects: reconcile resources %s/%s: %v", m.ID, m.ContainerName, err)
			} else {
				converged++
			}
			if m.ResourceLimits != nil {
				if err := s.containerLifecycle.SetResourceLimits(ctx, m.ContainerName, *m.ResourceLimits); err != nil {
					log.Printf("projects: reconcile resource overrides %s/%s: %v", m.ID, m.ContainerName, err)
				}
			}
		}
	}
	if converged > 0 {
		log.Printf("projects: resource envelope converged on %d container(s)", converged)
	}
	return nil
}

// statusForContainerState maps a runtime state to the persisted project status.
func statusForContainerState(state ContainerState) project.Status {
	switch state {
	case project.ContainerStateRunning:
		return project.StatusRunning
	case project.ContainerStateStopped:
		return project.StatusStopped
	case project.ContainerStateMissing:
		return project.StatusMissing
	default:
		return project.StatusUnknown
	}
}

// hasIPv4 reports whether the inspected container has an IPv4 address.
func hasIPv4(info ContainerInspect) bool {
	for _, n := range info.Network {
		for _, a := range n.Addresses {
			if strings.Count(a, ".") == 3 {
				return true
			}
		}
	}
	return false
}
