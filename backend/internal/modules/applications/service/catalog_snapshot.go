package service

import (
	"fmt"
	"io/fs"
	"sort"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// catalogEntry keeps the metadata, filesystem and programs from one load
// together. Only the metadata is exposed by Get and List.
type catalogEntry struct {
	application     Application
	source          fs.FS
	script          []byte
	uninstallScript []byte
	hostBinary      []byte
}

// catalogSnapshot indexes immutable entries by ID and display order. Reload
// swaps both indexes together after validation.
type catalogSnapshot struct {
	byID   map[string]*catalogEntry
	sorted []*catalogEntry
}

// newCatalogSnapshot returns an empty snapshot ready to load into.
func newCatalogSnapshot() catalogSnapshot {
	return catalogSnapshot{byID: make(map[string]*catalogEntry)}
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
	policy := manifestPolicy{
		binaryOnly: binaryOnly,
		// Only development fixtures use the historical upload decoder.
		legacyJSON: !binaryOnly && source == applications.SourceUploaded,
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
		entry, err := loadCatalogEntry(catalog, id, policy)
		if err != nil {
			err = fmt.Errorf("load application %q: %w", id, err)
			if reserve == nil {
				return nil, err
			}
			skip(id, err)
			continue
		}
		entry.application.Source = source
		s.byID[id] = entry
	}
	return skipped, nil
}

// sort lists the loaded applications by display name.
func (s *catalogSnapshot) sort() {
	for _, app := range s.byID {
		s.sorted = append(s.sorted, app)
	}
	sort.Slice(s.sorted, func(i, j int) bool { return s.sorted[i].application.Name < s.sorted[j].application.Name })
}
