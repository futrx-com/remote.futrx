package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// An uploaded application package is a ZIP of exactly what an applications/<id>/
// directory holds. Unpacked, it is indistinguishable from an application the binary
// was built with: the same application.json, the same install.sh, the same ui/ and
// backend/ conventions, and the same loader validating all of it.
//
// It lives in the server's state directory rather than in the binary, which is
// the whole point: updating Remote replaces the program and its built-in
// catalog, and leaves this directory — with every uploaded application, every
// installed instance and every setting — untouched.
//
// The on-disk layout (see applications.PackageStoreDir) is chosen so the store
// *is* a catalog filesystem: os.DirFS(<root>) loads through the same code path
// as the embedded catalog, with no second implementation to keep in step.

// PackageStore keeps uploaded application packages on disk and exposes them as
// a catalog filesystem.
type PackageStore struct {
	root string
	// mu serializes writers. A catalog reader goes through FS on the
	// committed application directories, which a writer only ever replaces by
	// rename, so it never observes a half-written package. List is the
	// exception: it reads the directory and the metadata files unlocked, and
	// those are written in place, so a listing taken during an upload can
	// show a package's previous metadata or none at all.
	mu sync.Mutex
	// now is injectable so tests can pin upload timestamps.
	now func() time.Time
	// reader judges each upload with the catalog's own loader.
	reader PackageReader
}

// PackageReader reads an uploaded package the way the application catalog
// will at install time. The applications service implements it, so the store
// validates a package with the catalog's own loader rather than a parallel
// set of checks that could drift from it.
type PackageReader interface {
	// ReadManifest returns the application.json at name in fsys, bounded to
	// applications.MaxManifestBytes.
	ReadManifest(fsys fs.FS, name string) ([]byte, error)
	// Describe loads and validates applications/<id> in the catalog fsys and
	// returns the id, name, version, and scopes its application.json declares.
	Describe(fsys fs.FS, id string) (applications.Package, error)
}

// NewPackageStore prepares the store rooted at dir, creating it if needed.
// reader judges every upload before it is published.
func NewPackageStore(dir string, reader PackageReader) (*PackageStore, error) {
	store := &PackageStore{root: dir, now: time.Now, reader: reader}
	for _, sub := range []string{applications.PackageApplicationsDir, applications.PackageMetaDir, applications.PackageStagingDir} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return nil, fmt.Errorf("prepare package store: %w", err)
		}
	}
	// A staging directory left behind by a crash holds no committed state, so
	// clearing it on start is safe and keeps failed uploads from accumulating.
	store.clearStaging()
	return store, nil
}

// FS exposes the committed packages as a catalog filesystem, with the same
// applications/<id>/ shape the embedded catalog has.
func (s *PackageStore) FS() fs.FS { return os.DirFS(s.root) }

// Add validates an uploaded archive and publishes it, replacing any earlier
// upload with the same id.
//
// reserve checks the ID in the staged manifest before the package is published.
//
// Nothing reaches the live catalog until the archive has been unpacked into a
// staging directory *and* loaded by the same validator the built-in catalog
// goes through. An upload that would not have produced a working application
// leaves the previous one exactly as it was.
func (s *PackageStore) Add(
	upload applications.PackageUpload,
	reserve func(string) error,
) (applications.PackageMutation, error) {

	staged, err := os.MkdirTemp(filepath.Join(s.root, applications.PackageStagingDir), "upload-")
	if err != nil {
		return applications.PackageMutation{}, fmt.Errorf("stage package: %w", err)
	}
	defer os.RemoveAll(staged)

	contents := filepath.Join(staged, "contents")
	size, checksum, err := stagePackageArchive(upload, staged, contents)
	if err != nil {
		return applications.PackageMutation{}, err
	}
	raw, err := s.reader.ReadManifest(os.DirFS(contents), "application.json")
	if err != nil {
		return applications.PackageMutation{}, fmt.Errorf("%w: %w", applications.ErrPackageInvalid, err)
	}
	id, err := applications.PackageID(raw)
	if err != nil {
		return applications.PackageMutation{}, err
	}
	if upload.ReleaseID != "" && upload.ReleaseID != id {
		return applications.PackageMutation{}, fmt.Errorf("%w: release id mismatch", applications.ErrPackageInvalid)
	}
	if err := reserve(id); err != nil {
		return applications.PackageMutation{}, err
	}
	parent := filepath.Join(staged, applications.PackageApplicationsDir)
	if err := os.Mkdir(parent, 0700); err != nil {
		return applications.PackageMutation{}, err
	}
	stagedDir := filepath.Join(parent, id)
	if err := os.Rename(contents, stagedDir); err != nil {
		return applications.PackageMutation{}, err
	}
	if upload.Binary != nil {
		if err := recordBinaries(stagedDir, *upload.Binary); err != nil {
			return applications.PackageMutation{}, fmt.Errorf("%w: %w", applications.ErrPackageInvalid, err)
		}
	}
	// The staged tree is laid out as a catalog of one, so the package is
	// validated by the catalog's loader itself — not by a parallel set of checks that
	// could drift from what the server will actually accept at install time.
	application, err := s.reader.Describe(os.DirFS(staged), id)
	if err != nil {
		return applications.PackageMutation{}, fmt.Errorf("%w: %s", applications.ErrPackageInvalid, err)
	}

	if upload.ReleaseID != "" {
		if application.Version != upload.ReleaseVersion {
			return applications.PackageMutation{}, fmt.Errorf("%w: release version mismatch", applications.ErrPackageInvalid)
		}
		// Archive extraction always discards ._ files. Only verified releases can
		// carry this marker, and it is swapped atomically with the application.
		marker, err := json.Marshal(upload.Predecessors)
		if err != nil {
			return applications.PackageMutation{}, err
		}
		if err = os.WriteFile(filepath.Join(stagedDir, applications.ReleaseMarkerFile), marker, 0600); err != nil {
			return applications.PackageMutation{}, err
		}
	}
	pkg := applications.Package{
		ID:         id,
		Name:       application.Name,
		Version:    application.Version,
		Scopes:     application.Scopes,
		Filename:   filepath.Base(filepath.Clean(upload.Filename)),
		Size:       size,
		SHA256:     checksum,
		UploadedAt: s.now().Unix(),
		UploadedBy: upload.Actor,
	}
	meta, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return applications.PackageMutation{}, err
	}
	stagedMeta := filepath.Join(staged, "meta.json")
	if err := os.WriteFile(stagedMeta, meta, 0600); err != nil {
		return applications.PackageMutation{}, fmt.Errorf("stage package metadata: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	replaced, err := s.publish(id, stagedDir, stagedMeta)
	if err != nil {
		return applications.PackageMutation{}, err
	}
	return applications.PackageMutation{Package: pkg, Replaced: replaced}, nil
}

// publish swaps a staged application directory into the committed catalog. The
// previous copy is moved aside first and only deleted once the new one is in
// place, so a failure mid-swap restores what was there rather than leaving the
// id with no directory at all.
func (s *PackageStore) publish(id, stagedDir, stagedMeta string) (bool, error) {
	live := filepath.Join(s.root, applications.PackageApplicationsDir, id)
	previous := live + ".replaced"
	_ = os.RemoveAll(previous)

	hadPrevious := false
	if _, err := os.Stat(live); err == nil {
		if err := os.Rename(live, previous); err != nil {
			return false, fmt.Errorf("replace package: %w", err)
		}
		hadPrevious = true
	}
	if err := os.Rename(stagedDir, live); err != nil {
		if hadPrevious {
			_ = os.Rename(previous, live)
		}
		return false, fmt.Errorf("publish package: %w", err)
	}
	if err := os.Rename(stagedMeta, s.metaPath(id)); err != nil {
		rollback := os.Rename(live, stagedDir)
		if hadPrevious && rollback == nil {
			rollback = os.Rename(previous, live)
		}
		return false, errors.Join(fmt.Errorf("publish package metadata: %w", err), rollback)
	}
	if hadPrevious {
		_ = os.RemoveAll(previous)
	}
	return hadPrevious, nil
}

// Remove deletes a stored package and its metadata.
func (s *PackageStore) Remove(id string) error {
	if !applications.ValidApplicationID(id) {
		return applications.ErrPackageNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	live := filepath.Join(s.root, applications.PackageApplicationsDir, id)
	if _, err := os.Stat(live); errors.Is(err, fs.ErrNotExist) {
		return applications.ErrPackageNotFound
	}
	if err := os.RemoveAll(live); err != nil {
		return fmt.Errorf("remove package: %w", err)
	}
	_ = os.Remove(s.metaPath(id))
	return nil
}

// List returns every stored package, newest upload first. A package whose
// directory exists but whose metadata does not is still listed: the catalog
// entry it produces is real, and hiding it would make it unremovable.
func (s *PackageStore) List() []applications.Package {
	entries, err := os.ReadDir(filepath.Join(s.root, applications.PackageApplicationsDir))
	if err != nil {
		return nil
	}
	out := make([]applications.Package, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !applications.ValidApplicationID(entry.Name()) {
			continue
		}
		pkg, err := s.readMeta(entry.Name())
		if err != nil {
			pkg = applications.Package{ID: entry.Name(), Name: entry.Name()}
		}
		out = append(out, pkg)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UploadedAt != out[j].UploadedAt {
			return out[i].UploadedAt > out[j].UploadedAt
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// metaPath is where the upload record of package id is kept.
func (s *PackageStore) metaPath(id string) string {
	return filepath.Join(s.root, applications.PackageMetaDir, id+".json")
}

// readMeta reads the upload record of package id.
func (s *PackageStore) readMeta(id string) (applications.Package, error) {
	raw, err := os.ReadFile(s.metaPath(id))
	if err != nil {
		return applications.Package{}, err
	}
	var pkg applications.Package
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return applications.Package{}, err
	}
	pkg.ID = id
	return pkg, nil
}

// clearStaging removes whatever a crashed upload left in staging.
func (s *PackageStore) clearStaging() {
	staging := filepath.Join(s.root, applications.PackageStagingDir)
	entries, err := os.ReadDir(staging)
	if err != nil {
		return
	}
	for _, entry := range entries {
		_ = os.RemoveAll(filepath.Join(staging, entry.Name()))
	}
}
