package service

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"

	"futrx.local/catalog"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
)

// Catalog is an in-memory, validated view of the installable applications:
// the ones compiled into the binary and, on a server with a package store,
// every package an administrator has uploaded into its state directory.
//
// It is a live view rather than a snapshot taken at boot: uploading or
// removing a package reloads it in place, so the installer, the application
// backend host and the HTTP handlers all see the new catalog without being
// rebuilt. Every read is therefore taken under a lock.
type Catalog struct {
	loader catalogLoader

	mu       sync.RWMutex
	snapshot catalogSnapshot
	// packageErrors records, per package id, why a stored package is not in
	// the catalog. It is reported rather than logged and forgotten, because
	// the files are still on disk and only an operator can act on them.
	packageErrors map[string]string
}

// PackageFiles keeps uploaded application packages and exposes them as a
// catalog filesystem, with the same applications/<id>/ shape the embedded
// catalog has. The module's storage.PackageStore implements it.
type PackageFiles interface {
	// FS exposes the committed packages as a catalog filesystem.
	FS() fs.FS
	// Add validates an uploaded archive and publishes it, replacing any
	// earlier upload with the same id. reserve checks the id in the staged
	// manifest before the package is published.
	Add(upload applications.PackageUpload, reserve func(id string) error) (applications.PackageMutation, error)
	// Remove deletes a stored package and its metadata. It returns
	// applications.ErrPackageNotFound when nothing is stored under id.
	Remove(id string) error
	// List returns every stored package, newest upload first.
	List() []applications.Package
}

var (
	_ Registry       = (*Catalog)(nil)
	_ PackageCatalog = (*Catalog)(nil)
)

// EmbeddedCatalog is the application catalog compiled into the binary. It is
// embedded by the module at the repository root rather than here, because
// go:embed cannot reach outside its own directory and the catalog is kept at
// applications/, where an app author finds it.
func EmbeddedCatalog() fs.FS { return catalog.FS }

// OpenCatalog loads the catalog: base, the catalog compiled into the binary,
// plus the packages administrators uploaded, which live under dataDir rather
// than in the binary so an update, which replaces the program and its
// built-in catalog, never touches them or the copies installed from them.
func OpenCatalog(base fs.FS, dataDir string) (*Catalog, error) {
	packages, err := storage.NewPackageStore(filepath.Join(dataDir, applications.PackageStoreDir), CatalogPackageReader{})
	if err != nil {
		return nil, fmt.Errorf("open application packages: %w", err)
	}
	return NewCatalog(base, packages)
}

// NewCatalog loads and validates every applications/<id>/application.json in
// base, plus — when packages is non-nil — every uploaded package stored in
// it.
//
// Taking the catalog as an argument is what keeps it a *set of applications*
// rather than a fixed list: the server loads the embedded one, and anything
// else — a test fixture, a catalog assembled from uploaded packages — goes
// through exactly the same validation.
func NewCatalog(base fs.FS, packages PackageFiles) (*Catalog, error) {
	c := &Catalog{loader: catalogLoader{base: base, packages: packages}}
	if err := c.Reload(); err != nil {
		return nil, err
	}
	return c, nil
}

// Reload rebuilds the catalog from the built-in applications and the package
// store. It returns an error only when the built-in catalog itself is
// unloadable; per-package failures are recorded and reported through
// Packages.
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
	defer c.mu.RUnlock()
	out := make([]Application, len(c.snapshot.sorted))
	for i, application := range c.snapshot.sorted {
		out[i] = cloneApplication(application)
	}
	return out
}

// Get returns the application with the given ID.
func (c *Catalog) Get(id string) (Application, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	application, ok := c.snapshot.byID[id]
	if !ok {
		return Application{}, false
	}
	return cloneApplication(application), true
}

// Script returns the install script bytes for an application ID.
func (c *Catalog) Script(id string) ([]byte, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.snapshot.scripts[id]
	return s, ok
}

// UninstallScript returns optional project-container cleanup for an application.
func (c *Catalog) UninstallScript(id string) ([]byte, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.snapshot.uninstallScripts[id]
	return s, ok
}

// UIAsset returns a file from an application's ui/ directory without
// permitting traversal into the rest of the catalog.
func (c *Catalog) UIAsset(applicationID, assetPath string) ([]byte, bool) {
	application, source, ok := c.source(applicationID)
	if !ok || application.UI == nil {
		return nil, false
	}
	return readUIAsset(source, applicationID, assetPath)
}

// Skill returns the SKILL.md an application ships under the given name. Only
// names the catalog already validated are readable, so a caller cannot reach
// outside the application's own skills directory.
func (c *Catalog) Skill(id, name string) ([]byte, bool) {
	application, source, ok := c.source(id)
	if !ok || source == nil {
		return nil, false
	}
	return readSkill(source, application, name)
}

// BackendBinary returns a copy of the validated host executable, if present.
func (c *Catalog) BackendBinary(id string) ([]byte, bool) {
	app, _, ok := c.source(id)
	return bytes.Clone(app.hostBinary), ok && app.hostBinary != nil
}

// BackendSource returns the Go source the application backend host compiles,
// rooted at backend/ and without backend/container/, for an application that
// ships a backend.
func (c *Catalog) BackendSource(applicationID string) (fs.FS, bool) {
	application, source, ok := c.source(applicationID)
	if !ok || application.Backend == nil || application.hostBinary != nil {
		return nil, false
	}
	return readBackendSource(source, applicationID)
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
		// What the app *is* — its name, version and the scopes it may be
		// installed at — is whatever the catalog loaded from the files on disk,
		// not whatever was recorded when it was uploaded. Reading it back from
		// the catalog is what keeps the management list from describing a
		// package by a stale copy of its own manifest.
		if application, ok := c.snapshot.byID[pkg.ID]; ok {
			view.Name = application.Name
			view.Version = application.Version
			view.Scopes = application.Scopes
		}
		listed = append(listed, view)
	}
	return listed
}

// AddPackage stores an uploaded archive and reloads the catalog, so the
// installer, the application backend host and the HTTP handlers see the new
// entry without anything being rebuilt or restarted.
func (c *Catalog) AddPackage(upload applications.PackageUpload) (applications.PackageMutation, error) {
	if c.loader.packages == nil {
		return applications.PackageMutation{}, applications.ErrPackagesUnavailable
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
	// A package can pass its own validation and still be kept out of the
	// catalog — the reload is the only place that knows. Reporting that here
	// keeps the upload from looking successful when nothing was added.
	if reason, failed := c.packageError(mutation.ID); failed {
		return applications.PackageMutation{}, fmt.Errorf("%w: %s", applications.ErrPackageInvalid, reason)
	}
	mutation.Replaced = mutation.Replaced || existing
	return mutation, nil
}

// RemovePackage deletes a stored package and reloads the catalog.
//
// The store is asked first, and a built-in id is refused only when nothing is
// stored under it. The two are not the same question: a release that builds in
// an application people had uploaded leaves their files on disk, shadowed and
// inert, and refusing on the id alone would make those the one kind of package
// that can never be removed.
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

// source returns the application and the filesystem it was loaded from.
func (c *Catalog) source(id string) (Application, fs.FS, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	application, ok := c.snapshot.byID[id]
	if !ok {
		return Application{}, nil, false
	}
	return application, c.snapshot.sources[id], true
}

// packageError returns why the stored package id is not in the catalog.
func (c *Catalog) packageError(id string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	reason, failed := c.packageErrors[id]
	return reason, failed
}

// reservePackageID refuses an id the binary already defines. Allowing it would
// mean an upload could redefine what a built-in application installs, which is
// a much larger claim than "add an application". It is the same role the
// catalog loader's own reserve callback plays, spelled the same way.
func (c *Catalog) reservePackageID(id string) error {
	if c.loader.isBuiltin(id) {
		return errPackageReserved(id)
	}
	return nil
}
