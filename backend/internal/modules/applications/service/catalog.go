package service

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"

	"futrx.local/catalog"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
)

// Catalog holds the validated applications available for installation. Reload
// replaces the in-memory snapshot after package changes so existing handlers
// and backend hosts see the new entries.
type Catalog struct {
	loader catalogLoader

	mu       sync.RWMutex
	snapshot catalogSnapshot
	// packageErrors records, per package id, why a stored package is not in
	// the catalog. It is reported rather than logged and forgotten, because
	// the files are still on disk and only an operator can act on them.
	packageErrors map[string]string
}

// PackageFiles exposes the persistent package store to the catalog.
type PackageFiles interface {
	// FS exposes the committed packages as a catalog filesystem.
	FS() fs.FS
	// Add validates a staged package, calls reserve to check its ID and
	// publishes it under applications/<id>/.
	Add(upload applications.PackageUpload, reserve func(id string) error) (applications.PackageMutation, error)
	// Remove deletes a stored package and its metadata. It returns
	// applications.ErrPackageNotFound when nothing is stored under id.
	Remove(id string) error
	// List returns stored packages, newest first.
	List() []applications.Package
}

var (
	_ Registry       = (*Catalog)(nil)
	_ PackageCatalog = (*Catalog)(nil)
)

// EmbeddedCatalog returns the base filesystem embedded by the root module.
// Remote ships an empty applications directory apart from its README.
// Development builds may include source fixtures.
func EmbeddedCatalog() fs.FS { return catalog.FS }

// OpenCatalog opens the runtime catalog. Every application must have a
// binary receipt issued when its signed archive was admitted.
func OpenCatalog(base fs.FS, dataDir string) (*Catalog, error) {
	packages, err := storage.NewPackageStore(filepath.Join(dataDir, applications.PackageStoreDir), CatalogPackageReader{})
	if err != nil {
		return nil, fmt.Errorf("open application packages: %w", err)
	}
	return openCatalog(catalogLoader{base: base, packages: packages, binaryOnly: true})
}

// NewCatalog validates author source trees and test fixtures. Server commands
// use OpenCatalog so this development path cannot admit source packages.
func NewCatalog(base fs.FS, packages PackageFiles) (*Catalog, error) {
	return openCatalog(catalogLoader{base: base, packages: packages})
}

// openCatalog builds the initial snapshot using the same policy as every reload.
func openCatalog(loader catalogLoader) (*Catalog, error) {
	c := &Catalog{loader: loader}
	if err := c.Reload(); err != nil {
		return nil, err
	}
	return c, nil
}

// Reload validates the base catalog and stored packages. Base errors abort the
// reload. Individual package failures appear in Packages.
func (c *Catalog) Reload() error {
	snapshot, failures, err := c.loader.load()
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.snapshot = snapshot
	c.packageErrors = failures
	c.mu.Unlock()
	return nil
}

// List returns the catalog sorted by display name.
func (c *Catalog) List() []Application {
	c.mu.RLock()
	entries := c.snapshot.sorted
	c.mu.RUnlock()

	out := make([]Application, len(entries))
	for i, entry := range entries {
		out[i] = cloneApplication(entry.application)
	}
	return out
}

// Get returns independent metadata for the given ID.
func (c *Catalog) Get(id string) (Application, bool) {
	entry := c.entry(id)
	if entry == nil {
		return Application{}, false
	}
	return cloneApplication(entry.application), true
}

// Script returns a copy of the install script for an application ID.
func (c *Catalog) Script(id string) ([]byte, bool) {
	entry := c.entry(id)
	if entry == nil {
		return nil, false
	}
	return bytes.Clone(entry.script), true
}

// UninstallScript returns a copy of the optional project cleanup script.
func (c *Catalog) UninstallScript(id string) ([]byte, bool) {
	entry := c.entry(id)
	if entry == nil || entry.application.Uninstall == "" {
		return nil, false
	}
	return bytes.Clone(entry.uninstallScript), true
}

// UIAsset returns a file from an application's ui/ directory without
// permitting traversal into the rest of the catalog.
func (c *Catalog) UIAsset(applicationID, assetPath string) ([]byte, bool) {
	entry := c.entry(applicationID)
	if entry == nil || entry.application.UI == nil {
		return nil, false
	}
	return readUIAsset(entry.source, applicationID, assetPath)
}

// Skill returns the SKILL.md an application ships under the given name. Only
// names the catalog already validated are readable, so a caller cannot reach
// outside the application's own skills directory.
func (c *Catalog) Skill(id, name string) ([]byte, bool) {
	entry := c.entry(id)
	if entry == nil {
		return nil, false
	}
	return readSkill(entry.source, entry.application, name)
}

// BackendBinary returns a copy of the validated host executable, if present.
func (c *Catalog) BackendBinary(id string) ([]byte, bool) {
	entry := c.entry(id)
	if entry == nil || entry.hostBinary == nil {
		return nil, false
	}
	return bytes.Clone(entry.hostBinary), true
}

// BackendSource exposes host source to development tools, excluding
// backend/container/. Runtime hosts use BackendBinary.
func (c *Catalog) BackendSource(applicationID string) (fs.FS, bool) {
	entry := c.entry(applicationID)
	if entry == nil || entry.application.Backend == nil || entry.hostBinary != nil {
		return nil, false
	}
	return readBackendSource(entry.source, applicationID)
}

// Packages lists the stored packages, annotating each with the reason it is
// not in the catalog when it failed to load.
func (c *Catalog) Packages() []PackageView {
	if c.loader.packages == nil {
		return nil
	}
	stored := c.loader.packages.List()

	c.mu.RLock()
	defer c.mu.RUnlock()

	listed := make([]PackageView, 0, len(stored))
	for _, pkg := range stored {
		view := PackageView{Package: pkg}
		if reason, failed := c.packageErrors[pkg.ID]; failed {
			view.Error = reason
			listed = append(listed, view)
			continue
		}
		// Use the current manifest for display fields and scopes. The stored
		// record describes the archive at the time it was added.
		if entry := c.snapshot.byID[pkg.ID]; entry != nil {
			application := entry.application
			view.Name = application.Name
			view.Version = application.Version
			view.Scopes = slices.Clone(application.Scopes)
		}
		listed = append(listed, view)
	}
	return listed
}

// AddPackage stages and publishes a package, then reloads the catalog. Runtime
// catalogs require binary metadata from a verified release.
func (c *Catalog) AddPackage(upload applications.PackageUpload) (applications.PackageMutation, error) {
	if c.loader.packages == nil {
		return applications.PackageMutation{}, applications.ErrPackagesUnavailable
	}
	if c.loader.binaryOnly && upload.Binary == nil {
		return applications.PackageMutation{}, fmt.Errorf("%w: a signed precompiled application is required", applications.ErrPackageInvalid)
	}
	reserve := c.reservePackageID
	existing := false
	if upload.ReleaseID != "" {
		_, existing = c.Get(upload.ReleaseID)
		reserve = func(string) error { return nil }
	}
	mutation, err := c.loader.packages.Add(upload, reserve)
	if err != nil {
		return applications.PackageMutation{}, err
	}
	if err := c.Reload(); err != nil {
		return applications.PackageMutation{}, err
	}
	// Report any reload failure for this ID even if the package passed
	// validation in isolation.
	if reason, failed := c.packageError(mutation.ID); failed {
		return applications.PackageMutation{}, fmt.Errorf("%w: %s", applications.ErrPackageInvalid, reason)
	}
	mutation.Replaced = mutation.Replaced || existing
	return mutation, nil
}

// RemovePackage removes stored files and reloads the catalog. A stored package
// hidden by a base entry can still be removed. The base entry itself is
// read-only.
func (c *Catalog) RemovePackage(id string) error {
	if c.loader.packages == nil {
		return applications.ErrPackagesUnavailable
	}
	if err := c.loader.packages.Remove(id); err != nil {
		if errors.Is(err, applications.ErrPackageNotFound) && c.loader.isBuiltin(id) {
			return errPackageReserved(id)
		}
		return err
	}
	return c.Reload()
}

// entry remains valid after unlocking because reload replaces the snapshot
// without mutating any previously published entries.
func (c *Catalog) entry(id string) *catalogEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snapshot.byID[id]
}

// packageError returns why the stored package id is not in the catalog.
func (c *Catalog) packageError(id string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	reason, failed := c.packageErrors[id]
	return reason, failed
}

// reservePackageID protects base entries when adding development archives.
// Marketplace releases carry explicit replacement history, checked by
// reserveStored on reload.
func (c *Catalog) reservePackageID(id string) error {
	if c.loader.isBuiltin(id) {
		return errPackageReserved(id)
	}
	return nil
}
