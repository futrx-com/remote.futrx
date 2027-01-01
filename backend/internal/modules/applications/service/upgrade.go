package service

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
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

	if ctx.Err() != nil {
		return UpgradeOutcome{}, false
	}
	snapshot, found, err := u.inventory.store.Get(ctx, instanceID)
	if err != nil || !found {
		return UpgradeOutcome{}, false
	}
	if snapshot.Scope == applications.ScopeProject && u.projects != nil {
		if _, err := u.projects.ContainerName(ctx, snapshot.ProjectID); errors.Is(err, project.ErrNotFound) {
			if deleteErr := u.inventory.store.Delete(ctx, snapshot.ID); deleteErr != nil {
				log.Printf("applications: delete orphan instance %s: %v", snapshot.ID, deleteErr)
			}
			return UpgradeOutcome{}, false
		}
	}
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
	// Package updates never start projects. ProjectReady reconciles a deferred
	// copy on the next successful start, using its previous status and version.
	if inst.Scope == applications.ScopeProject && u.projects != nil {
		ready, checkErr := u.projects.ReadyForUpgrade(ctx, inst.ProjectID)
		if errors.Is(checkErr, project.ErrSetupFailed) {
			name := inst.ContainerName
			if name == "" {
				name = inst.ProjectID
			}
			outcome.Error = fmt.Sprintf("Update pending for project %s. Fix /workspace/setup.sh and start the project to finish the update.", name)
			return outcome, true
		}
		if checkErr == nil && !ready {
			return UpgradeOutcome{}, false
		}
		err = checkErr
	}
	if err == nil {
		err = u.reinstall(ctx, application, &inst)
	}
	if err != nil {
		outcome.Error = err.Error()
		// A canceled upgrade retains its previous version for the next pass.
		if ctx.Err() == nil {
			_ = u.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
		}
	}
	return outcome, true
}

// needsUpgrade reports whether an instance's container side was provisioned by
// a different application release or container build than the catalog now
// holds.
//
// Include previous installations that still have managed files to retire.
func needsUpgrade(inst applications.Instance, application Application) bool {
	return needsProvisioning(inst, application) && (inst.ApplicationVersion != application.Version ||
		inst.ContainerBuildVersion != application.containerBuildVersion())
}

// needsProvisioning includes releases that drop their final command or
// project skill. Those instances still need a last cleanup pass.
func needsProvisioning(inst applications.Instance, app Application) bool {
	return app.NeedsContainer() || inst.ContainerBuildVersion != "" ||
		(inst.Scope == applications.ScopeProject && (len(app.Skills) != 0 || inst.ManagedSkills))
}

// recordProvisioning tracks what this instance installed, independently of
// the current catalog. Failed upgrades retain the old values for retry.
func recordProvisioning(inst *applications.Instance, app Application) {
	inst.RecoveryPending = false
	inst.ApplicationVersion = app.Version
	inst.ContainerBuildVersion = app.containerBuildVersion()
	inst.ManagedSkills = inst.Scope == applications.ScopeProject && len(app.Skills) != 0
}

// prepareUpgradeTarget resolves the target when a formerly host-only
// application starts shipping commands or project skills.
func prepareUpgradeTarget(ctx context.Context, inst *applications.Instance, projects ProjectContainers) error {
	if inst.Scope == applications.ScopeGlobal {
		if inst.ContainerName == "" {
			inst.ContainerName = appContainerName(inst.ID)
		}
		return nil
	}
	return resolveProjectTarget(ctx, inst, projects)
}

// resolveProjectTarget also works during restore, when the project is
// already running and asking it to start again could reenter restore.
func resolveProjectTarget(ctx context.Context, inst *applications.Instance, projects ProjectContainers) error {
	if inst.ContainerName != "" {
		return nil
	}
	if projects == nil {
		return applications.ErrUnavailable
	}
	name, err := projects.ContainerName(ctx, inst.ProjectID)
	if err != nil {
		return err
	}
	inst.ContainerName = name
	return nil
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
	if err := prepareUpgradeTarget(ctx, inst, u.projects); err != nil {
		return err
	}
	// Stop the old backend before replacing the software it talks to. Its next
	// launch uses the current package executable.
	if err := u.backends.stop(ctx, application, *inst); err != nil {
		return err
	}
	if err := u.installer.Install(ctx, InstallSpec{Application: application, Instance: *inst}); err != nil {
		return err
	}
	recordProvisioning(inst, application)
	return u.inventory.saveStatus(ctx, inst, applications.StatusRunning, "")
}

// outdated reinstalls running copies whose container side is older than
// the catalog, leaving copies in project containers that are not running.
func (u *upgrader) outdated(ctx context.Context, globalsOnly bool) []UpgradeOutcome {
	list := u.inventory.store.ListAll
	if globalsOnly {
		list = u.inventory.store.ListGlobal
	}
	instances, err := list(ctx)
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
