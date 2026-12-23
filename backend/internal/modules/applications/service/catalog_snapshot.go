package service

import (
	"fmt"
	"io/fs"
	"path"
	"sort"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// catalogSnapshot is one immutable loaded catalog. Swapping the whole value
// under the catalog's lock is what keeps a reload atomic: a reader never sees
// an application whose script or asset filesystem has not landed yet.
type catalogSnapshot struct {
	byID map[string]Application
	// sources records the filesystem for each entry so asset and development
	// source lookups use the same files that supplied its manifest.
	sources map[string]fs.FS
	// scripts maps application ID -> install script bytes, including payload
	// staging when needed.
	scripts map[string][]byte
	// uninstallScripts are optional cleanup programs for project containers.
	uninstallScripts map[string][]byte
	sorted           []Application
}

// newCatalogSnapshot returns an empty snapshot ready to load into.
func newCatalogSnapshot() catalogSnapshot {
	return catalogSnapshot{
		byID:             map[string]Application{},
		sources:          map[string]fs.FS{},
		scripts:          map[string][]byte{},
		uninstallScripts: map[string][]byte{},
	}
}

// load reads applications/<id>/ using the selected binary policy. Base entries
// must all load. For stored packages, reserve checks ID conflicts and
// validation failures are reported by ID.
func (s *catalogSnapshot) load(catalog fs.FS, source ApplicationSource, reserve func(string) error, binaryOnly bool) (map[string]string, error) {
	entries, err := fs.ReadDir(catalog, applications.CatalogDir)
	if err != nil {
		return nil, fmt.Errorf("read application catalog: %w", err)
	}
	var skipped map[string]string
	skip := func(id string, err error) {
		if skipped == nil {
			skipped = map[string]string{}
		}
		skipped[id] = err.Error()
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		if applications.IsCatalogMetadataDirectory(id) {
			continue
		}
		if reserve != nil {
			if err := reserve(id); err != nil {
				skip(id, err)
				continue
			}
		}
		load := loadApplication
		if binaryOnly {
			load = loadBinaryApplication
		} else if source == applications.SourceUploaded {
			// Development fixtures still exercise the historical upload decoder.
			load = loadPersistedApplication
		}
		application, script, err := load(catalog, id)
		if err != nil {
			err = fmt.Errorf("load application %q: %w", id, err)
			if reserve == nil {
				return nil, err
			}
			skip(id, err)
			continue
		}
		var cleanup []byte
		if application.Uninstall != "" {
			cleanup, err = fs.ReadFile(catalog, path.Join(applications.CatalogDir, id, application.Uninstall))
			if err != nil {
				err = fmt.Errorf("read uninstall script for %q: %w", id, err)
				if reserve == nil {
					return nil, err
				}
				skip(id, err)
				continue
			}
		}
		application.Source = source
		_, markerErr := fs.Stat(catalog, path.Join(applications.CatalogDir, id, applications.PrivateMarkerFile))
		application.Private = source == applications.SourceUploaded && markerErr == nil
		s.byID[id] = application
		s.sources[id] = catalog
		s.scripts[id] = script
		delete(s.uninstallScripts, id)
		if application.Uninstall != "" {
			// Managed files are removed by the installer after the custom hook.
			if application.Container != nil {
				cleanup = append([]byte("set -euo pipefail\n"), cleanup...)
			}
			s.uninstallScripts[id] = cleanup
		}
	}
	return skipped, nil
}

// sort lists the loaded applications by display name.
func (s *catalogSnapshot) sort() {
	for _, app := range s.byID {
		s.sorted = append(s.sorted, app)
	}
	sort.Slice(s.sorted, func(i, j int) bool { return s.sorted[i].Name < s.sorted[j].Name })
}
