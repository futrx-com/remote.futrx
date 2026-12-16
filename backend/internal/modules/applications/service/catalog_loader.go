package service

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// catalogLoader combines a base filesystem with individually validated
// packages. The runtime requires binary receipts on both paths. Development
// catalogs can also load source fixtures.
type catalogLoader struct {
	// base supplies the initial catalog and is empty of apps in production.
	base fs.FS
	// packages supplies stored releases when a package store is present.
	packages   PackageFiles
	binaryOnly bool
}

// load fails on an invalid base catalog. It records individual package
// failures by ID and treats an unreadable package directory as empty.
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

// reserveStored allows a stored release to replace a base entry only when its
// server-written predecessor list includes the base version.
func (l catalogLoader) reserveStored(loaded map[string]*catalogEntry, id string) error {
	if base, ok := loaded[id]; ok {
		marker, err := fs.ReadFile(l.packages.FS(), path.Join(applications.CatalogDir, id, applications.ReleaseMarkerFile))
		var previous []string
		if err != nil || json.Unmarshal(marker, &previous) != nil || !slices.Contains(previous, base.application.Version) {
			return errPackageSuperseded(id)
		}
	}
	return nil
}

// isBuiltin checks whether the base filesystem contains this ID.
func (l catalogLoader) isBuiltin(id string) bool {
	_, err := fs.Stat(l.base, path.Join(applications.CatalogDir, id, "application.json"))
	return fs.ValidPath(id) && err == nil
}

// errPackageReserved reports a conflict with a read-only base entry.
func errPackageReserved(id string) error {
	return fmt.Errorf("%w: %q", applications.ErrPackageReserved, id)
}

// errPackageSuperseded explains why a stored package is hidden by a base
// entry. The stored files remain available for removal.
func errPackageSuperseded(id string) error {
	return fmt.Errorf("%w: %q", applications.ErrPackageSuperseded, id)
}
