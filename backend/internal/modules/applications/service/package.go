package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// packageManager coordinates marketplace releases, installed copies and
// package removal.
type packageManager struct {
	catalog   PackageCatalog
	inventory *inventory
	backends  *backendRunner
	lifecycle *lifecycle
	upgrades  *upgrader
	events    *lifecycleEvents
	// permissions registers the permissions the catalog declares after each
	// catalog change; nil registers nothing.
	permissions *permissionSync
	// writes serializes every change to the stored packages.
	writes sync.Mutex
}

// PackageView is a stored package as the API reports it: the record on disk,
// plus what is only true of this server at this moment. None of the added
// fields is written to the metadata file, and none survives a restart — they
// are re-derived from the installed instances and from the catalog's last
// load. Package is embedded rather than copied field by field, so the JSON
// stays the single flat object the UI already reads.
type PackageView struct {
	applications.Package
	// Installs are the copies of this package currently installed, in every
	// scope. Removing a package has to deal with them, so listing them is what
	// turns "uninstall this everywhere first" from a dead end into a decision
	// the caller can actually make.
	Installs []PackageInstall `json:"installs,omitempty"`
	// Upgraded reports the results of reprovisioning outdated instances after
	// a release change.
	Upgraded []UpgradeOutcome `json:"upgraded,omitempty"`
	// Error explains why a stored package failed to load. It stays visible to
	// administrators for cleanup.
	Error string `json:"error,omitempty"`
}

// PackageInstall is one installed copy of a package, named well enough for a
// caller to recognise it before agreeing to remove it.
type PackageInstall struct {
	ApplicationVersion string                      `json:"applicationVersion,omitempty"`
	InstanceID         string                      `json:"instanceId"`
	Name               string                      `json:"name"`
	Scope              applications.Scope          `json:"scope"`
	ProjectID          string                      `json:"projectId,omitempty"`
	Status             applications.InstanceStatus `json:"status"`
}

// RemovePackageRequest asks for a package to be deleted.
type RemovePackageRequest struct {
	ID string
	// UninstallInstalled uninstalls every installed copy first. Without it a
	// package that is in use is refused, because deleting it out from under a
	// running app would leave that app pointing at a catalog entry that no
	// longer exists.
	//
	// This is the caller's decision rather than the server's, because the two
	// answers destroy different things: refusing costs a round trip, and
	// uninstalling can delete a database's container along with its data.
	UninstallInstalled bool
}

// list returns stored packages and their installation status.
func (p *packageManager) list(ctx context.Context) ([]PackageView, error) {
	if p.catalog == nil {
		return nil, applications.ErrPackagesUnavailable
	}
	list := p.catalog.Packages()
	if list == nil {
		return []PackageView{}, nil
	}
	installs, err := p.inventory.installsByApplication(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		// Copies of a superseded ID belong to the active base entry.
		if p.supersededByBuiltin(list[i].ID) {
			continue
		}
		list[i].Installs = installs[list[i].ID]
	}
	return list, nil
}

// supersededByBuiltin reports whether the stored package was skipped in favor
// of a base entry with the same ID.
func (p *packageManager) supersededByBuiltin(id string) bool {
	application, ok := p.inventory.registry.Get(id)
	return ok && application.Source == applications.SourceBuiltin
}

// store applies a verified release under the package write lock. Replacement
// refreshes catalog assets and invalidates running backends. Running container
// copies are reprovisioned when the application version or command identity
// changes. Stopped copies catch up on their next start.
func (p *packageManager) store(ctx context.Context, upload applications.PackageUpload) (PackageView, error) {
	if p.catalog == nil {
		return PackageView{}, applications.ErrPackagesUnavailable
	}
	if upload.Archive == nil {
		return PackageView{}, fmt.Errorf("%w: the archive is empty", applications.ErrPackageInvalid)
	}
	stored, err := p.catalog.AddPackage(upload)
	// A failure during reload can leave a changed catalog. Sync permissions
	// even when AddPackage returns an error.
	p.permissions.sync(ctx, upload.ReleaseID)
	if err != nil {
		return PackageView{}, err
	}
	if stored.Replaced {
		// AddPackage has already atomically swapped the registry view. Retire
		// every old process before upgrading: a later call must use the new
		// executable even while container reconciliation is still in progress.
		// Application-wide invalidation also covers launches not yet visible in
		// the instance store and remains correct when ListAll fails below.
		if p.backends.host != nil {
			p.backends.host.InvalidateApplication(stored.ID)
		}
	} else {
		p.events.added(ctx, stored.ID)
	}
	pkg := PackageView{Package: stored.Package}
	// Re-provision the container side of every instance the new version made
	// stale. A replacement already invalidated all of its backend processes, so
	// every later call comes back on the current executable.
	instances, err := p.inventory.store.ListAll(ctx)
	if err != nil {
		if stored.Replaced {
			p.events.updated(ctx, stored.ID)
		}
		return pkg, nil
	}
	pkg.Upgraded = p.upgrades.instances(ctx, pkg.ID, instances)
	// Publish only after every stale running copy has either converged or
	// recorded its failure. The event may be routed back to a newly declared
	// subscriber; it must not lazily launch that backend against old container
	// state while an upgrade is still waiting for the same instance lock.
	if stored.Replaced {
		p.events.updated(ctx, stored.ID)
	}
	return pkg, nil
}

// remove deletes a stored package and reports which copies it uninstalled.
func (p *packageManager) remove(ctx context.Context, req RemovePackageRequest) ([]PackageInstall, error) {
	p.writes.Lock()
	defer p.writes.Unlock()
	if p.catalog == nil {
		return nil, applications.ErrPackagesUnavailable
	}
	installs, err := p.inventory.installsOf(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	// Removing a shadowed package must leave the active base entry and its
	// instances alone.
	superseded := p.supersededByBuiltin(req.ID)
	if superseded {
		installs = nil
	}
	if len(installs) > 0 && !req.UninstallInstalled {
		// Naming where it is installed is the difference between an error a
		// caller can act on and one that just says no: "uninstall it
		// everywhere" is useless advice without an "everywhere".
		return nil, fmt.Errorf("%w: %s", applications.ErrPackageInUse, describeInstalls(installs))
	}
	for i := range installs {
		if err := p.uninstallForRemoval(ctx, req.ID, installs[i]); err != nil {
			// The list is what a caller reports on a removal that happened, so
			// one that did not returns only the failure — which already names
			// the copy that stopped it and why.
			return nil, fmt.Errorf(
				"%w: could not uninstall %s: %s", applications.ErrPackageInUse, describeInstall(installs[i]), err)
		}
	}
	err = p.catalog.RemovePackage(req.ID)
	// The files may be gone and the reload may still have failed.
	p.permissions.sync(ctx, req.ID)
	if err != nil {
		return installs, err
	}
	if !superseded && p.backends.host != nil {
		if err := p.backends.host.RemoveApplicationCache(req.ID); err != nil {
			p.events.deleted(ctx, req.ID)
			return installs, fmt.Errorf("package removed, clearing backend cache: %w", err)
		}
	}
	p.events.deleted(ctx, req.ID)
	return installs, nil
}

// uninstallForRemoval removes one copy on the way to deleting its
// package.
//
// An application the catalog can no longer load — a package broken by a server
// update, say — cannot be torn down the ordinary way, because the description
// of what to tear down is exactly what is missing. Dropping the record is then
// the only move that does not strand the operator with a package they can
// neither repair nor remove.
//
// The half that does not need the application is still cleaned up: a backend process
// is addressed by instance id alone, so it is stopped and its data deleted
// rather than left running as a child of the server that nothing points at any
// more. Only the container side — which needs the application to describe it — is
// left, and is the operator's to clean up in LXD.
func (p *packageManager) uninstallForRemoval(
	ctx context.Context,
	applicationID string,
	install PackageInstall,
) error {
	err := p.lifecycle.uninstall(ctx, install.InstanceID)
	switch {
	case err == nil, errors.Is(err, applications.ErrNotFound):
		return nil
	case errors.Is(err, applications.ErrUnknownApplication):
		return p.removeUnknownInstance(ctx, applicationID, install.InstanceID)
	default:
		return err
	}
}

// removeUnknownInstance drops the record and backend of a copy whose
// application the catalog can no longer load.
func (p *packageManager) removeUnknownInstance(
	ctx context.Context,
	applicationID, instanceID string,
) error {
	unlock := p.inventory.locks.lock(instanceID)
	defer unlock()

	current, found, err := p.inventory.store.Get(ctx, instanceID)
	if err != nil || !found {
		return err
	}
	if current.ApplicationID != applicationID {
		return fmt.Errorf(
			"instance %s no longer belongs to application %s",
			instanceID,
			applicationID,
		)
	}
	if p.backends.host != nil {
		if err := p.backends.host.Remove(ctx, instanceID); err != nil {
			return err
		}
	}
	if err := p.inventory.store.Delete(ctx, instanceID); err != nil {
		return err
	}
	p.events.uninstalled(ctx, current)
	return nil
}

// describeInstalls names where a package is still installed.
func describeInstalls(installs []PackageInstall) string {
	described := make([]string, 0, len(installs))
	for _, install := range installs {
		described = append(described, describeInstall(install))
	}
	return "still installed " + strings.Join(described, ", ")
}

// describeInstall names where one copy is installed.
func describeInstall(install PackageInstall) string {
	if install.Scope == applications.ScopeProject {
		return fmt.Sprintf("in project %s", install.ProjectID)
	}
	return "globally"
}
