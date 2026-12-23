package storage

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// availablePackageBytes reports the free space for an unprivileged writer in dir.
func availablePackageBytes(dir string) (uint64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return 0, fmt.Errorf("check package storage: %w", err)
	}
	return uint64(stat.Bavail) * uint64(stat.Bsize), nil
}

// stagePackageArchive hashes the incoming stream once and uses the private
// staging directory for the random access required by archive/zip.
func stagePackageArchive(upload applications.PackageUpload, staged, contents string) (int64, string, error) {
	if upload.Archive == nil {
		return 0, "", fmt.Errorf("%w: the archive is empty", applications.ErrPackageInvalid)
	}
	archive, err := os.OpenFile(filepath.Join(staged, "release.zip"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return 0, "", err
	}
	defer archive.Close()
	if upload.ContentLength > 0 {
		available, err := availablePackageBytes(staged)
		if err != nil {
			return 0, "", err
		}
		if uint64(upload.ContentLength) > available {
			return 0, "", fmt.Errorf("download needs %d bytes, %d available: %w", upload.ContentLength, available, syscall.ENOSPC)
		}
	}
	if upload.PrivateReserved != nil {
		if upload.Binary != nil || upload.ReleaseID != "" || upload.ContentLength > applications.MaxBinaryArchiveBytes {
			return 0, "", fmt.Errorf("%w: invalid private upload", applications.ErrPackageInvalid)
		}
		upload.Archive = io.LimitReader(upload.Archive, applications.MaxBinaryArchiveBytes+1)
	} else if b := upload.Binary; b != nil {
		if upload.ReleaseID == "" || upload.ReleaseVersion == "" || b.Size <= 0 || b.Size > applications.MaxBinaryArchiveBytes {
			return 0, "", fmt.Errorf("%w: invalid binary release", applications.ErrPackageInvalid)
		}
		upload.Archive = io.LimitReader(upload.Archive, b.Size+1)
	}
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(archive, digest), upload.Archive)
	if err != nil {
		return 0, "", fmt.Errorf("download package: %w", err)
	}
	if upload.PrivateReserved != nil && size > applications.MaxBinaryArchiveBytes {
		return 0, "", fmt.Errorf("%w: ZIP exceeds 64 MiB", applications.ErrPackageInvalid)
	}
	if upload.Binary != nil && size != upload.Binary.Size {
		return 0, "", fmt.Errorf("%w: binary archive size mismatch", applications.ErrPackageInvalid)
	}
	checksum := hex.EncodeToString(digest.Sum(nil))
	if upload.ReleaseID != "" && checksum != upload.ExpectedSHA256 {
		return 0, "", fmt.Errorf("%w: marketplace archive checksum verification failed", applications.ErrPackageInvalid)
	}

	if err := extractPackageArchive(archive, size, contents, upload.Binary != nil || upload.PrivateReserved != nil); err != nil {
		return 0, "", err
	}
	return size, checksum, nil
}

// extractPackageArchive streams regular files into a private staging tree.
func extractPackageArchive(data io.ReaderAt, size int64, dir string, binary bool) error {
	reader, err := zip.NewReader(data, size)
	if err != nil {
		return fmt.Errorf("%w: not a readable ZIP archive (%s)", applications.ErrPackageInvalid, err)
	}
	remaining, err := availablePackageBytes(filepath.Dir(dir))
	if err != nil {
		return err
	}

	if binary && len(reader.File) > applications.MaxBinaryFiles {
		return fmt.Errorf("%w: too many binary package files", applications.ErrPackageInvalid)
	}
	var expanded uint64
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
		if binary {
			if entry.UncompressedSize64 > applications.MaxBinaryExpandedBytes-expanded {
				return fmt.Errorf("%w: binary package exceeds expanded size limit", applications.ErrPackageInvalid)
			}
			expanded += entry.UncompressedSize64
		}
		if entry.UncompressedSize64 > remaining {
			return fmt.Errorf("not enough space to unpack %q: %w", name, syscall.ENOSPC)
		}
		remaining -= entry.UncompressedSize64
		names = append(names, name)
		members = append(members, entry)
	}
	prefix, err := packageRootPrefix(names)
	if err != nil {
		return err
	}

	seen := make(map[string]bool, len(members))
	for i, entry := range members {
		name := strings.TrimPrefix(names[i], prefix)
		if seen[name] {
			return fmt.Errorf("%w: %q appears twice in the archive", applications.ErrPackageInvalid, name)
		}
		seen[name] = true
		if err := extractPackageEntry(entry, filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			return err
		}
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
		return "", false, fmt.Errorf("%w: unsafe path %q in the archive", applications.ErrPackageInvalid, entry.Name)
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
			applications.ErrPackageInvalid, entry.Name)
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

// missingManifest is the error for an archive without application.json.
func missingManifest() error {
	return fmt.Errorf(
		"%w: no application.json found — the archive must hold the application's files at its root, "+
			"or inside a single folder", applications.ErrPackageInvalid)
}

// extractPackageEntry writes one archive member to target, which must not exist.
func extractPackageEntry(entry *zip.File, target string) error {
	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("%w: cannot read %q (%s)", applications.ErrPackageInvalid, entry.Name, err)
	}
	defer source.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return fmt.Errorf("stage package: %w", err)
	}
	dest, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("stage package: %w", err)
	}
	_, err = io.Copy(dest, source)
	closeErr := dest.Close()
	if err != nil {
		var writeErr *os.PathError
		if errors.As(err, &writeErr) {
			return err
		}
		return fmt.Errorf("%w: cannot extract %q (%s)", applications.ErrPackageInvalid, entry.Name, err)
	}
	return closeErr
}
