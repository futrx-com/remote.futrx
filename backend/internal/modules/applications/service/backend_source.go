package service

import (
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// hostBackendSource exposes backend/ to the host compiler while making the
// container-only subtree absent. Keeping that boundary in the filesystem
// handed to the builder means container programs cannot enter a host build,
// its fingerprint, or its generated module accidentally.
type hostBackendSource struct {
	fs.FS
}

// hostBackendRoot preserves fs.ReadDirFile's batched semantics while skipping
// the one top-level directory owned by the container build.
type hostBackendRoot struct {
	fs.File
	directory fs.ReadDirFile
}

// resolveBackendSource resolves which directory under backend/ the host
// compiles and reports whether the application carries host source at all.
//
// backend/ is the current layout. A package main under backend/api/ remains a
// legacy fallback so uploaded packages created before the composition root
// moved keep building across a server update.
//
// backend/container/ is an independent capability and does not, by itself,
// opt the application into a host RPC process.
func resolveBackendSource(fsys fs.FS, root string) (string, bool) {
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") ||
			strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		return root, true
	}

	api := path.Join(root, applications.BackendAPIDir)
	if info, err := fs.Stat(fsys, api); err == nil && info.IsDir() {
		return api, true
	}
	for _, entry := range entries {
		if entry.Name() != applications.BackendContainerDir {
			return root, true
		}
	}
	return "", false
}

// loadApplicationBackend resolves an application's backend/ directory into a validated
// descriptor. It checks the shape the build depends on — that there is Go
// source, that it is a program rather than a library, and that it does not
// carry its own module — because every one of those failures would otherwise
// surface as a compiler error on a production server at install time.
func loadApplicationBackend(fsys fs.FS, root string, declared *ApplicationBackend, precompiled bool) (*ApplicationBackend, error) {
	if precompiled {
		return backendSettings(declared)
	}
	if _, err := fs.Stat(fsys, root); err != nil {
		if declared != nil {
			return nil, fmt.Errorf("application.json declares backend but %s does not exist", root)
		}
		return nil, nil
	}
	source, ok := resolveBackendSource(fsys, root)
	if !ok {
		if declared != nil {
			return nil, fmt.Errorf("application.json declares backend but %s has no host source", root)
		}
		return nil, nil
	}

	backend, err := backendSettings(declared)
	if err != nil {
		return nil, err
	}
	if err := validateBackendLayout(fsys, root, source); err != nil {
		return nil, err
	}
	return backend, nil
}

// backendSettings validates the same manifest policy for both backend formats.
func backendSettings(declared *ApplicationBackend) (*ApplicationBackend, error) {
	backend := ApplicationBackend{}
	if declared != nil {
		backend = *declared
	}
	if backend.Access != "" && !backend.Access.Valid() {
		return nil, fmt.Errorf("invalid access %q", backend.Access)
	}
	if backend.TimeoutMS < 0 {
		return nil, fmt.Errorf("timeoutMs must not be negative")
	}
	return &backend, nil
}

// validateBackendLayout checks the generated host module as a whole, then its
// canonical or legacy executable entry-point directory.
func validateBackendLayout(fsys fs.FS, root, source string) error {
	if err := rejectHostModuleControlFiles(fsys, root); err != nil {
		return err
	}
	if source != root {
		if err := rejectStrayBackendRoot(fsys, root); err != nil {
			return err
		}
	}
	return validateBackendSource(fsys, source)
}

// rejectHostModuleControlFiles keeps the generated module authoritative across
// the root and every child host package. backend/container is a separate build
// context and may intentionally carry its own module.
func rejectHostModuleControlFiles(fsys fs.FS, root string) error {
	container := path.Join(root, applications.BackendContainerDir)
	return fs.WalkDir(fsys, root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && name == container {
			return fs.SkipDir
		}
		if entry.IsDir() || !isModuleControlFile(entry.Name()) {
			return nil
		}
		return fmt.Errorf("%s is not supported: the server generates the backend module", name)
	})
}

// isModuleControlFile reports whether name is a Go module or workspace file.
func isModuleControlFile(name string) bool {
	switch name {
	case "go.mod", "go.sum", "go.work", "go.work.sum":
		return true
	default:
		return false
	}
}

// rejectStrayBackendRoot enforces that a legacy backend/api executable has no
// competing root Go source. Module files are forbidden in either layout.
func rejectStrayBackendRoot(fsys fs.FS, root string) error {
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		return fmt.Errorf("read %s: %w", root, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if isModuleControlFile(name) {
			return fmt.Errorf(
				"%s/%s is not supported: the server generates the backend module", root, name)
		}
		if strings.HasSuffix(name, ".go") {
			return fmt.Errorf(
				"%s/%s conflicts with legacy executable %s",
				root, name, path.Join(root, applications.BackendAPIDir))
		}
	}
	return nil
}

// validateBackendSource enforces what the build directory the server generates
// can actually compile: package main at the root of the compiled directory, and
// no module file of its own, since the server writes one that pins the SDK.
func validateBackendSource(fsys fs.FS, root string) error {
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		return fmt.Errorf("read %s: %w", root, err)
	}
	mainFiles := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			continue
		}
		if isModuleControlFile(name) {
			return fmt.Errorf(
				"%s/%s is not supported: the server generates the backend module", root, name)
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		pkg, err := packageName(fsys, path.Join(root, name))
		if err != nil {
			return err
		}
		if pkg != "main" {
			return fmt.Errorf("%s/%s declares package %q, want main", root, name, pkg)
		}
		mainFiles++
	}
	if mainFiles == 0 {
		return fmt.Errorf("%s contains no package main source", root)
	}
	return nil
}

// packageName returns the package clause of a Go source file.
func packageName(fsys fs.FS, name string) (string, error) {
	source, err := fs.ReadFile(fsys, name)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.PackageClauseOnly)
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", name, err)
	}
	return file.Name.Name, nil
}

// readBackendSource returns the Go source the application backend host
// compiles, rooted at backend/. The root is the current executable
// composition layer and its child directories are importable support
// packages. A legacy api/ executable remains accepted. Unlike ui/ assets these
// bytes are never served, so there is no path-traversal surface here: a caller
// gets the host subtree or nothing.
//
// backend/container/ is deliberately outside whatever this returns. That
// source is built inside the target container, so handing it to the host
// compiler would be wrong, and including it would make the build fingerprint
// change whenever container-only code changed.
func readBackendSource(catalog fs.FS, applicationID string) (fs.FS, bool) {
	root := path.Join(applications.CatalogDir, applicationID, applications.BackendDir)
	_, ok := resolveBackendSource(catalog, root)
	if !ok {
		return nil, false
	}
	sub, err := fs.Sub(catalog, root)
	if err != nil {
		return nil, false
	}
	return hostBackendSource{sub}, true
}

// Open opens name, reporting the container subtree as absent.
func (source hostBackendSource) Open(name string) (fs.File, error) {
	if isContainerSourcePath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	file, err := source.FS.Open(name)
	if err != nil || name != "." {
		return file, err
	}
	directory, ok := file.(fs.ReadDirFile)
	if !ok {
		return file, nil
	}
	return &hostBackendRoot{File: file, directory: directory}, nil
}

// ReadDir lists name, leaving the container subtree out of the root.
func (source hostBackendSource) ReadDir(name string) ([]fs.DirEntry, error) {
	if isContainerSourcePath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	entries, err := fs.ReadDir(source.FS, name)
	if err != nil || name != "." {
		return entries, err
	}
	return withoutContainerEntry(entries), nil
}

// isContainerSourcePath reports whether name is in the container subtree.
func isContainerSourcePath(name string) bool {
	return name == applications.BackendContainerDir || strings.HasPrefix(name, applications.BackendContainerDir+"/")
}

// withoutContainerEntry drops the container directory from entries.
func withoutContainerEntry(entries []fs.DirEntry) []fs.DirEntry {
	filtered := make([]fs.DirEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Name() != applications.BackendContainerDir {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// ReadDir reads up to n root entries, skipping the container directory.
func (root *hostBackendRoot) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		entries, err := root.directory.ReadDir(n)
		return withoutContainerEntry(entries), err
	}

	entries := make([]fs.DirEntry, 0, n)
	for len(entries) < n {
		batch, err := root.directory.ReadDir(n - len(entries))
		entries = append(entries, withoutContainerEntry(batch)...)
		if err != nil {
			if err == io.EOF && len(entries) > 0 {
				return entries, nil
			}
			return entries, err
		}
		if len(batch) == 0 {
			if len(entries) > 0 {
				return entries, nil
			}
			return nil, io.EOF
		}
	}
	return entries, nil
}
