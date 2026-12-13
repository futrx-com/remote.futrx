package service

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// loadApplicationUI resolves an application's ui/ directory into a validated descriptor.
// The directory opts the application in; layout conventions fill fields omitted from
// application.json, while explicitly declared paths always win.
func loadApplicationUI(fsys fs.FS, root string, declared *ApplicationUI) (*ApplicationUI, error) {
	if _, err := fs.Stat(fsys, root); err != nil {
		if declared != nil {
			return nil, fmt.Errorf("application.json declares ui but %s does not exist", root)
		}
		return nil, nil
	}

	ui := ApplicationUI{}
	if declared != nil {
		ui = *declared
	}
	discoverApplicationUI(fsys, root, &ui)
	if ui.Entry == "" && len(ui.Styles) == 0 && len(ui.Views) == 0 && !hasAnyFile(fsys, root) {
		return nil, fmt.Errorf("%s exists but is empty", root)
	}
	if err := validateApplicationUI(fsys, root, ui); err != nil {
		return nil, err
	}
	return &ui, nil
}

// discoverApplicationUI fills the fields application.json left empty from
// the ui/ layout conventions.
func discoverApplicationUI(fsys fs.FS, root string, ui *ApplicationUI) {
	if ui.Entry == "" && pathExists(fsys, path.Join(root, applications.DefaultUIEntry)) {
		ui.Entry = applications.DefaultUIEntry
	}
	if ui.Styles == nil {
		ui.Styles = discoverUIAssets(fsys, root, "style", ".css")
	}
	if ui.Views != nil {
		return
	}
	ui.Views = map[string]string{}
	for _, rel := range discoverUIAssets(fsys, root, "views", ".html") {
		ui.Views[strings.TrimSuffix(path.Base(rel), ".html")] = rel
	}
}

// validateApplicationUI checks that every path the descriptor names stays
// inside ui/ and exists.
func validateApplicationUI(fsys fs.FS, root string, ui ApplicationUI) error {
	check := func(field, rel string) error {
		clean, ok := cleanUIPath(rel)
		if !ok {
			return fmt.Errorf("%s: invalid path %q", field, rel)
		}
		if !pathExists(fsys, path.Join(root, clean)) {
			return fmt.Errorf("%s: %s not found", field, rel)
		}
		return nil
	}
	if ui.Entry != "" {
		if err := check("entry", ui.Entry); err != nil {
			return err
		}
	}
	for _, style := range ui.Styles {
		if err := check("styles", style); err != nil {
			return err
		}
	}
	for name, view := range ui.Views {
		if err := check("views["+name+"]", view); err != nil {
			return err
		}
	}
	return nil
}

// pathExists reports whether name exists in fsys.
func pathExists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)
	return err == nil
}

// hasAnyFile permits asset-only UI directories while rejecting empty ones.
func hasAnyFile(fsys fs.FS, root string) bool {
	found := false
	_ = fs.WalkDir(fsys, root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || found {
			return err
		}
		found = !entry.IsDir()
		return nil
	})
	return found
}

// discoverUIAssets returns matching direct children in deterministic order.
func discoverUIAssets(fsys fs.FS, root, directory, extension string) []string {
	entries, err := fs.ReadDir(fsys, path.Join(root, directory))
	if err != nil {
		return nil
	}
	assets := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), extension) {
			continue
		}
		assets = append(assets, path.Join(directory, entry.Name()))
	}
	sort.Strings(assets)
	return assets
}

// cleanUIPath normalizes a path and rejects anything outside an application's ui/.
func cleanUIPath(relativePath string) (string, bool) {
	relativePath = strings.TrimSpace(relativePath)
	if relativePath == "" || strings.HasPrefix(relativePath, "/") || strings.Contains(relativePath, "\\") {
		return "", false
	}
	clean := path.Clean(relativePath)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}

// readUIAsset returns a file from an application's ui/ directory in catalog
// without permitting traversal into the rest of the catalog.
func readUIAsset(catalog fs.FS, applicationID, assetPath string) ([]byte, bool) {
	clean, ok := cleanUIPath(assetPath)
	if !ok {
		return nil, false
	}
	data, err := fs.ReadFile(catalog, path.Join(applications.CatalogDir, applicationID, "ui", clean))
	if err != nil {
		return nil, false
	}
	return data, true
}
