package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// The server and the offline migration store precompiled releases under
// DATA_DIR/app-packages. The marketplace client verifies the signed catalog
// and supplies the expected archive digest and executable layout. The store
// checks the archive against that metadata before publishing it.
//
// applications/<id>/ holds the extracted release and server-written receipts.
// meta/<id>.json records the package details. Instance records, settings and
// backend data live separately under DATA_DIR/applications.

// PackageStore exposes committed packages to the catalog and stages changes
// under the same filesystem root.
type PackageStore struct {
	root string
	// mu serializes publication and removal. Staging and validation can run
	// concurrently. Readers take no lock. The package directory and metadata
	// are renamed separately, so a listing can briefly miss an entry or see
	// its previous metadata.
	mu sync.Mutex
	// now lets tests pin the time a package was added.
	now func() time.Time
	// reader validates staged contents with the catalog loader.
	reader PackageReader
}

// PackageReader lets storage check a staged package using the same manifest
// and application validation as the catalog.
type PackageReader interface {
	// ReadManifest returns the application.json at name in fsys, bounded to
	// applications.MaxManifestBytes.
	ReadManifest(fsys fs.FS, name string) ([]byte, error)
	// Describe loads and validates applications/<id> in the catalog fsys and
	// returns the id, name, version, and scopes its application.json declares.
	Describe(fsys fs.FS, id string) (applications.Package, error)
}

// NewPackageStore creates the package directories and clears abandoned staging
// files. Open it before starting any writers.
func NewPackageStore(dir string, reader PackageReader) (*PackageStore, error) {
	store := &PackageStore{root: dir, now: time.Now, reader: reader}
	for _, sub := range []string{applications.PackageApplicationsDir, applications.PackageMetaDir, applications.PackageStagingDir} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return nil, fmt.Errorf("prepare package store: %w", err)
		}
	}
	// Staged files can be discarded because the catalog never reads them.
	store.clearStaging()
	return store, nil
}

// FS exposes the store root. The catalog reads applications/<id>/ and ignores
// the staging and metadata directories.
func (s *PackageStore) FS() fs.FS { return os.DirFS(s.root) }

// Add stages an archive, checks the manifest ID with reserve and validates the
// package before replacing the stored release. For binary releases it records
// the hashes of the extracted executables for verification on reload.
// Development fixtures may omit binary metadata.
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
	if upload.PrivateReserved[id] {
		return applications.PackageMutation{}, fmt.Errorf("%w: %s belongs to the marketplace", applications.ErrPackageReserved, id)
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
	if upload.PrivateReserved != nil {
		layout, err := privateLayout(stagedDir, size)
		if err != nil {
			return applications.PackageMutation{}, fmt.Errorf("%w: %w", applications.ErrPackageInvalid, err)
		}
		upload.Binary = &layout
		if err = os.WriteFile(filepath.Join(stagedDir, applications.PrivateMarkerFile), nil, 0600); err != nil {
			return applications.PackageMutation{}, err
		}
	}
	if upload.Binary != nil {
		if err := recordBinaries(stagedDir, *upload.Binary); err != nil {
			return applications.PackageMutation{}, fmt.Errorf("%w: %w", applications.ErrPackageInvalid, err)
		}
	}
	// Describe expects a catalog root containing applications/<id>/.
	application, err := s.reader.Describe(os.DirFS(staged), id)
	if err != nil {
		return applications.PackageMutation{}, fmt.Errorf("%w: %s", applications.ErrPackageInvalid, err)
	}

	if upload.ReleaseID != "" {
		if application.Version != upload.ReleaseVersion {
			return applications.PackageMutation{}, fmt.Errorf("%w: release version mismatch", applications.ErrPackageInvalid)
		}
		// Record the signed predecessor list alongside the package. Extraction
		// discards archive entries with the reserved ._ prefix.
		marker, err := json.Marshal(upload.Predecessors)
		if err != nil {
			return applications.PackageMutation{}, err
		}
		if err = os.WriteFile(filepath.Join(stagedDir, applications.ReleaseMarkerFile), marker, 0600); err != nil {
			return applications.PackageMutation{}, err
		}
	}
	pkg := applications.Package{
		Private:    upload.PrivateReserved != nil,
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
	if err := s.checkPrivateReplacement(pkg); err != nil {
		return applications.PackageMutation{}, err
	}
	replaced, err := s.publish(id, stagedDir, stagedMeta)
	if err != nil {
		return applications.PackageMutation{}, err
	}
	return applications.PackageMutation{Package: pkg, Replaced: replaced}, nil
}

// publish moves the previous package aside, then renames the staged directory
// and metadata into place. If either rename fails, it attempts to restore the
// previous package.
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

// Remove deletes the package directory and attempts to remove its metadata.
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

// List returns stored packages newest first. Even a directory with missing or
// unreadable metadata remains visible by ID so an administrator can remove it.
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

// metaPath locates the stored metadata for id.
func (s *PackageStore) metaPath(id string) string {
	return filepath.Join(s.root, applications.PackageMetaDir, id+".json")
}

// readMeta reads the stored package metadata for id.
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

// clearStaging removes files left by interrupted package writes.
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

// DeveloperMode grants permission to admit new packages. Turning it off
// leaves prior admissions and their instance records intact.
func (s *PackageStore) DeveloperMode() bool {
	b, err := os.ReadFile(filepath.Join(s.root, "developer-mode"))
	return err == nil && string(b) == "enabled\n"
}

// SetDeveloperMode persists an explicit administrator decision.
func (s *PackageStore) SetDeveloperMode(enabled bool) error {
	value := "disabled\n"
	if enabled {
		value = "enabled\n"
	}
	return corestorage.ReplaceFile(filepath.Join(s.root, "developer-mode"), []byte(value), 0600)
}

// checkPrivateReplacement blocks cross-origin updates and private downgrades under the writer lock.
func (s *PackageStore) checkPrivateReplacement(pkg applications.Package) error {
	if pkg.Private && privateVersion(pkg.Version) == nil {
		return fmt.Errorf("%w: use a MAJOR.MINOR.PATCH version", applications.ErrPackageInvalid)
	}
	live := filepath.Join(s.root, applications.PackageApplicationsDir, pkg.ID)
	if _, err := os.Lstat(live); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	_, err := os.Lstat(filepath.Join(live, applications.PrivateMarkerFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if (err == nil) != pkg.Private {
		return fmt.Errorf("%w: cannot change package origin for %s", applications.ErrPackageReserved, pkg.ID)
	}
	if pkg.Private {
		prev, err := s.readMeta(pkg.ID)
		if err != nil {
			return err
		}
		if !prev.Private || privateVersion(prev.Version) == nil || slices.Compare(privateVersion(pkg.Version), privateVersion(prev.Version)) <= 0 {
			return fmt.Errorf("%w: upload a newer private version than %s", applications.ErrInvalidState, prev.Version)
		}
	}
	return nil
}
