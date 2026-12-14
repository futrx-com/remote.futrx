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
	// sources maps application ID -> the filesystem it was loaded from, so
	// assets and backend source are read from the right catalog once more than
	// one is in play.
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

// load reads every applications/<id> in catalog and adds it to the snapshot.
// It returns the reason each application was left out, keyed by id.
//
// reserve is nil for the built-in catalog and non-nil for uploaded packages:
// when it is set, an application it rejects — or one that fails validation —
// is skipped with its reason reported instead of failing the whole load.
func (s *catalogSnapshot) load(catalog fs.FS, source ApplicationSource, reserve func(string) error) (map[string]string, error) {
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
		if source == applications.SourceUploaded {
			// Stored uploads predate the strict manifest decoder and deliberately
			// survive Remote upgrades. Keep the old encoding/json compatibility
			// rules for those already-committed files; the package store validates
			// every new or replacement upload strictly before publishing it.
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
		s.byID[id] = application
		s.sources[id] = catalog
		s.scripts[id] = script
		delete(s.uninstallScripts, id)
		if application.Uninstall != "" || application.Container != nil {
			s.uninstallScripts[id] = containerCleanup(application, cleanup)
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
