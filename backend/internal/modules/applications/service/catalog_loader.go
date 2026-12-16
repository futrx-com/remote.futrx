package service

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// catalogLoader builds catalog snapshots: the built-in applications from base
// and, when packages is set, the uploaded ones stored beside them.
//
// The two halves are held to different standards on purpose. A built-in
// application that does not load is a broken build and fails the load. An
// uploaded package that does not load is one administrator's file, possibly
// written against a different version of Remote: it is skipped with its
// reason recorded, because refusing to boot the whole server over it would
// turn one bad upload into an outage.
type catalogLoader struct {
	// base is the catalog compiled into the binary. It always loads, and a
	// failure to load it is a build error rather than an operational one.
	base fs.FS
	// packages holds uploaded packages, or nil on a server that does not
	// accept uploads.
	packages   PackageFiles
	binaryOnly bool
}

// load builds a fresh snapshot from the built-in applications and the package
// store. It returns an error only when the built-in catalog itself is
// unloadable; per-package failures are returned by id. A failure to read the
// package directory at all is neither: it is swallowed here, and the empty
// listing it also produces is all the caller sees.
func (l catalogLoader) load() (catalogSnapshot, map[string]string, error) {
	snapshot := newCatalogSnapshot()
	if _, err := snapshot.load(l.base, applications.SourceBuiltin, nil, l.binaryOnly); err != nil {
		return catalogSnapshot{}, nil, err
	}
	failures := map[string]string{}
	if l.packages != nil {
		reserve := func(id string) error { return l.reserveStored(snapshot.byID, id) }
		// snapshot.load only returns an error here if the packages directory
		// itself is unreadable, which is a store problem rather than a package
		// problem; skipped is nil then and the loop below does nothing.
		skipped, _ := snapshot.load(l.packages.FS(), applications.SourceUploaded, reserve, l.binaryOnly)
		for id, reason := range skipped {
			failures[id] = reason
		}
	}
	snapshot.sort()
	return snapshot, failures, nil
}

// reserveStored decides whether the stored package id may load beside the
// applications already loaded. A package whose id has since been built into
// the binary is superseded, unless it is a verified marketplace release that
// replaces the built-in version.
func (l catalogLoader) reserveStored(loaded map[string]Application, id string) error {
	if base, ok := loaded[id]; ok {
		marker, err := fs.ReadFile(l.packages.FS(), path.Join(applications.CatalogDir, id, applications.ReleaseMarkerFile))
		var previous []string
		if err != nil || json.Unmarshal(marker, &previous) != nil || !slices.Contains(previous, base.Version) {
			return errPackageSuperseded(id)
		}
	}
	return nil
}

// isBuiltin reports whether the catalog entry with this id comes from the
// binary rather than from an upload.
func (l catalogLoader) isBuiltin(id string) bool {
	_, err := fs.Stat(l.base, path.Join(applications.CatalogDir, id, "application.json"))
	return fs.ValidPath(id) && err == nil
}

// errPackageReserved states the one rule that keeps an upload from redefining
// a built-in application. Both the id check made before an archive is written
// and the one made while reloading the catalog answer with this, so an
// operator sees the same refusal wherever it is raised.
func errPackageReserved(id string) error {
	return fmt.Errorf("%w: %q", applications.ErrPackageReserved, id)
}

// errPackageSuperseded is what a stored package is told when the id it was
// uploaded under has since been built into the binary. Nothing was rejected —
// the built-in application is being served and these files are not — so the
// reason shown beside it in the package list says that, and says they can go.
func errPackageSuperseded(id string) error {
	return fmt.Errorf("%w: %q", applications.ErrPackageSuperseded, id)
}
