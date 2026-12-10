package applications

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/config/constants"
	svc "github.com/futrx-com/remote.futrx.com/internal/service/applications"
)

// Limits on an uploaded archive. They bound what a single admin request can
// make the server write and read before the catalog loader ever sees it.
const (
	// maxPackageExpanded caps the total size of everything unpacked, which is
	// what a compression bomb would otherwise blow past.
	maxPackageExpanded = 192 << 20
	// maxPackageFile caps any single member.
	maxPackageFile = 64 << 20
	// maxPackageEntries caps the member count, bounding path handling and
	// inode use independently of size.
	maxPackageEntries = 8192
)

// packageIDPattern is what an application id may look like. It is deliberately
// narrower than a filename: the id becomes a directory name, a URL path
// segment, a Go build directory and a container-facing identifier, so anything
// needing escaping anywhere is refused once, here.
var packageIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// stagePackageArchive hashes the incoming stream once and uses the private
// staging directory for the random access required by archive/zip.
func stagePackageArchive(upload svc.PackageUpload, staged, contents string) (int64, string, error) {
	if upload.Archive == nil {
		return 0, "", fmt.Errorf("%w: the archive is empty", svc.ErrPackageInvalid)
	}
	archive, err := os.OpenFile(filepath.Join(staged, "release.zip"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return 0, "", err
	}
	defer archive.Close()
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(archive, digest), io.LimitReader(upload.Archive, constants.MaxApplicationPackageArchiveBytes+1))
	if err != nil {
		return 0, "", fmt.Errorf("download package: %w", err)
	}
	if size > constants.MaxApplicationPackageArchiveBytes {
		return 0, "", fmt.Errorf("%w: the archive is larger than %d MiB", svc.ErrPackageInvalid, constants.MaxApplicationPackageArchiveBytes>>20)
	}
	checksum := hex.EncodeToString(digest.Sum(nil))
	if upload.ReleaseID != "" && checksum != upload.ExpectedSHA256 {
		return 0, "", fmt.Errorf("%w: marketplace archive checksum verification failed", svc.ErrPackageInvalid)
	}

	if err := extractPackageArchive(archive, size, contents); err != nil {
		return 0, "", err
	}
	return size, checksum, nil
}

// extractPackageArchive streams regular files into a private staging tree.
func extractPackageArchive(data io.ReaderAt, size int64, dir string) error {
	reader, err := zip.NewReader(data, size)
	if err != nil {
		return fmt.Errorf("%w: not a readable ZIP archive (%s)", svc.ErrPackageInvalid, err)
	}
	if len(reader.File) > maxPackageEntries {
		return fmt.Errorf(
			"%w: the archive holds more than %d files", svc.ErrPackageInvalid, maxPackageEntries)
	}

	names := make([]string, 0, len(reader.File))
	members := make([]*zip.File, 0, len(reader.File))
	for _, entry := range reader.File {
		name, keep, err := packageEntryName(entry)
		if err != nil {
			return err
		}
		if !keep {
			continue
		}
		names = append(names, name)
		members = append(members, entry)
	}
	prefix, err := packageRootPrefix(names)
	if err != nil {
		return err
	}

	var total int64
	seen := make(map[string]bool, len(members))
	for i, entry := range members {
		name := strings.TrimPrefix(names[i], prefix)
		if seen[name] {
			return fmt.Errorf("%w: %q appears twice in the archive", svc.ErrPackageInvalid, name)
		}
		seen[name] = true
		remaining := int64(maxPackageExpanded) - total
		if entry.UncompressedSize64 > uint64(remaining) {
			return fmt.Errorf("%w: archive exceeds %d MiB unpacked", svc.ErrPackageInvalid, maxPackageExpanded>>20)
		}
		n, err := extractPackageEntry(entry, filepath.Join(dir, filepath.FromSlash(name)), min(int64(maxPackageFile), remaining))
		if err != nil {
			return err
		}
		total += n
	}
	return nil
}

// packageEntryName normalizes one archive member's path and decides whether it
// is part of the package at all. Directory entries and archiver bookkeeping
// carry nothing, so they are dropped rather than rejected; anything that could
// escape the application directory, or that is not a plain file, is rejected.
func packageEntryName(entry *zip.File) (name string, keep bool, err error) {
	raw := strings.ReplaceAll(entry.Name, `\`, "/")
	if strings.HasSuffix(raw, "/") {
		return "", false, nil
	}
	clean := path.Clean(raw)
	if !fs.ValidPath(clean) || clean == "." || strings.HasPrefix(clean, "../") {
		return "", false, fmt.Errorf("%w: unsafe path %q in the archive", svc.ErrPackageInvalid, entry.Name)
	}
	if isArchiveNoise(clean) {
		return "", false, nil
	}
	mode := entry.Mode()
	if mode.IsDir() {
		return "", false, nil
	}
	if !mode.IsRegular() {
		return "", false, fmt.Errorf(
			"%w: %q is a symlink or special file; a package may contain only regular files",
			svc.ErrPackageInvalid, entry.Name)
	}
	if entry.UncompressedSize64 > maxPackageFile {
		return "", false, fmt.Errorf(
			"%w: %q is larger than %d MiB", svc.ErrPackageInvalid, entry.Name, maxPackageFile>>20)
	}
	return clean, true, nil
}

// isArchiveNoise matches the bookkeeping desktop archivers add. Keeping it
// would fail the "one top-level directory" check and litter the application
// directory with files no application ever declares.
func isArchiveNoise(name string) bool {
	if name == "__MACOSX" || strings.HasPrefix(name, "__MACOSX/") {
		return true
	}
	base := path.Base(name)
	return base == ".DS_Store" || base == "Thumbs.db" || strings.HasPrefix(base, "._")
}

// packageRootPrefix finds the prefix to strip so application.json lands at the root.
func packageRootPrefix(names []string) (string, error) {
	for _, name := range names {
		if name == "application.json" {
			return "", nil
		}
	}
	// No application.json at the root: accept a single wrapping directory, which is
	// what compressing the application folder itself produces.
	root := ""
	for _, name := range names {
		top, _, nested := strings.Cut(name, "/")
		if !nested {
			return "", missingManifest()
		}
		if root == "" {
			root = top
			continue
		}
		if root != top {
			return "", missingManifest()
		}
	}
	if root == "" {
		return "", missingManifest()
	}
	for _, name := range names {
		if name == root+"/application.json" {
			return root + "/", nil
		}
	}
	return "", missingManifest()
}

func missingManifest() error {
	return fmt.Errorf(
		"%w: no application.json found — the archive must hold the application's files at its root, "+
			"or inside a single folder", svc.ErrPackageInvalid)
}

func extractPackageEntry(entry *zip.File, target string, limit int64) (int64, error) {
	source, err := entry.Open()
	if err != nil {
		return 0, fmt.Errorf("%w: cannot read %q (%s)", svc.ErrPackageInvalid, entry.Name, err)
	}
	defer source.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return 0, fmt.Errorf("stage package: %w", err)
	}
	dest, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return 0, fmt.Errorf("stage package: %w", err)
	}
	n, err := io.Copy(dest, io.LimitReader(source, limit+1))
	closeErr := dest.Close()
	if err != nil {
		var writeErr *os.PathError
		if errors.As(err, &writeErr) {
			return 0, err
		}
		return 0, fmt.Errorf("%w: cannot extract %q (%s)", svc.ErrPackageInvalid, entry.Name, err)
	}
	if n > limit {
		return 0, fmt.Errorf("%w: unpacked size limit exceeded at %q", svc.ErrPackageInvalid, entry.Name)
	}
	return n, closeErr
}

// packageID reads the id the package claims. It comes from application.json and
// nowhere else: deriving it from the uploaded filename would let the same
// package install under two ids depending on what the browser called the file.
func packageID(raw []byte) (string, error) {
	var manifest struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return "", fmt.Errorf("%w: application.json is not valid JSON (%s)", svc.ErrPackageInvalid, err)
	}
	id := strings.TrimSpace(manifest.ID)
	if id == "" {
		return "", fmt.Errorf(
			`%w: application.json must set "id" — it is the application's permanent identity`,
			svc.ErrPackageInvalid)
	}
	if !packageIDPattern.MatchString(id) {
		return "", fmt.Errorf(
			"%w: id %q must be lowercase letters, digits and dashes, starting with a letter or digit",
			svc.ErrPackageInvalid, id)
	}
	if isCatalogMetadataDirectory(id) {
		return "", fmt.Errorf("%w: id %q is reserved", svc.ErrPackageInvalid, id)
	}
	return id, nil
}
