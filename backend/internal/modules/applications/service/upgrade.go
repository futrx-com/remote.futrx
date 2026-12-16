package service

import (
	"context"
	"log"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// upgrader re-provisions installed copies whose container side is older than
// the catalog: after a package replacement, at startup, and when a project
// container comes back up.
type upgrader struct {
	inventory *inventory
	installer Installer
	projects  ProjectContainers
	backends  *backendRunner
}

// An instance records the manifest version and, for managed container
// commands, a build identity derived from the version and content digest.
// Compare these values for equality. The signed catalog determines which
// releases may replace earlier versions.
//
// Only instances that provision a container need reinstallation. Catalog
// reload and backend invalidation refresh UI assets and host programs.

// instances attempts each outdated running copy independently and reports
// per-instance results. A failed install does not undo package publication.
// Stopped instances wait for their next start.
func (u *upgrader) instances(ctx context.Context, applicationID string, instances []applications.Instance) []UpgradeOutcome {
	if _, ok := u.inventory.registry.Get(applicationID); !ok {
		return nil
	}
	var outcomes []UpgradeOutcome
	for _, snapshot := range instances {
		if snapshot.ApplicationID != applicationID {
			continue
		}
		if outcome, upgraded := u.instance(ctx, applicationID, snapshot.ID); upgraded {
			outcomes = append(outcomes, outcome)
		}
	}
	return outcomes
}

// instance reloads and re-evaluates the candidate under its instance
// lock. storePackage supplies a ListAll snapshot, but a concurrent Stop or
// Uninstall may have committed since that snapshot was taken; stale data must
// never resurrect or recreate that copy.
func (u *upgrader) instance(
	ctx context.Context,
	applicationID, instanceID string,
) (UpgradeOutcome, bool) {
	unlock := u.inventory.locks.lock(instanceID)
	defer unlock()

	inst, application, err := u.inventory.load(ctx, instanceID)
	if err != nil || inst.ApplicationID != applicationID || inst.Status == applications.StatusStopped {
		return UpgradeOutcome{}, false
	}
	if !needsUpgrade(inst, application) {
		return UpgradeOutcome{}, false
	}
	outcome := UpgradeOutcome{
		InstanceID: inst.ID,
		Name:       inst.Name,
		Scope:      inst.Scope,
		ProjectID:  inst.ProjectID,
		From:       inst.ApplicationVersion,
		To:         application.Version,
	}
	if err := u.reinstall(ctx, application, &inst); err != nil {
		outcome.Error = err.Error()
		_ = u.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
	}
	return outcome, true
}

// needsUpgrade reports whether an instance's container side was provisioned by
// a different application release or container build than the catalog now
// holds.
//
// Only applications that reach a container can be stale. A backend-only
// application installs nothing to re-install; its new code is picked up by
// restarting the backend.
func needsUpgrade(inst applications.Instance, application Application) bool {
	return application.NeedsContainer() && (inst.ApplicationVersion != application.Version ||
		inst.ContainerBuildVersion != application.containerBuildVersion())
}

// reinstall re-runs an instance's install script against the current application and
// records the version it now holds. It reuses the instance's existing
// container, port and resolved env, so an upgrade changes the software without
// changing where the app lives or what clients already connect to.
func (u *upgrader) reinstall(ctx context.Context, application Application, inst *applications.Instance) error {
	if u.installer == nil {
		return applications.ErrUnavailable
	}
	if err := reconcileInstanceEnv(application, inst); err != nil {
		return err
	}
	if inst.Scope == applications.ScopeProject && u.projects != nil {
		if err := u.projects.EnsureRunning(ctx, inst.ProjectID); err != nil {
			return err
		}
	}
	// Stop the old backend before replacing the software it talks to. Its next
	// launch uses the current package executable.
	if err := u.backends.stop(ctx, application, *inst); err != nil {
		return err
	}
	if err := u.installer.Install(ctx, InstallSpec{Application: application, Instance: *inst}); err != nil {
		return err
	}
	inst.ApplicationVersion = application.Version
	inst.ContainerBuildVersion = application.containerBuildVersion()
	return u.inventory.saveStatus(ctx, inst, applications.StatusRunning, "")
}

// outdated reinstalls running copies whose container side is older than
// the catalog, leaving copies in project containers that are not running.
func (u *upgrader) outdated(ctx context.Context) []UpgradeOutcome {
	instances, err := u.inventory.store.ListAll(ctx)
	if err != nil {
		log.Printf("applications: list instances to upgrade: %v", err)
		return nil
	}
	running, _ := u.projects.(RunningProjects)
	var outcomes []UpgradeOutcome
	for _, snapshot := range instances {
		if ctx.Err() != nil {
			break
		}
		if snapshot.Status == applications.StatusStopped {
			continue
		}
		if snapshot.Scope == applications.ScopeProject {
			if running == nil {
				continue
			}
			if up, err := running.Running(ctx, snapshot.ProjectID); err != nil || !up {
				continue
			}
		}
		if outcome, upgraded := u.instance(ctx, snapshot.ApplicationID, snapshot.ID); upgraded {
			logUpgrade(outcome)
			outcomes = append(outcomes, outcome)
		}
	}
	return outcomes
}

// project reinstalls the outdated running copies in one project.
func (u *upgrader) project(ctx context.Context, projectID string) []UpgradeOutcome {
	instances, err := u.inventory.store.ListProject(ctx, projectID)
	if err != nil {
		log.Printf("applications: list project %s instances to upgrade: %v", projectID, err)
		return nil
	}
	var outcomes []UpgradeOutcome
	for _, snapshot := range instances {
		if ctx.Err() != nil {
			break
		}
		if outcome, upgraded := u.instance(ctx, snapshot.ApplicationID, snapshot.ID); upgraded {
			logUpgrade(outcome)
			outcomes = append(outcomes, outcome)
		}
	}
	return outcomes
}

// logUpgrade reports automatic upgrades. Marketplace requests return the
// per-instance results directly to the administrator.
func logUpgrade(outcome UpgradeOutcome) {
	if outcome.Error != "" {
		log.Printf("applications: upgrade %s (%s) from %q to %q failed: %s",
			outcome.Name, outcome.InstanceID, outcome.From, outcome.To, outcome.Error)
		return
	}
	log.Printf("applications: upgraded %s (%s) from %q to %q", outcome.Name, outcome.InstanceID, outcome.From, outcome.To)
}
