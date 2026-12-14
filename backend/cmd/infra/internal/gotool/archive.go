package gotool

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// archive is a downloaded .tar.gz Go distribution on disk.
type archive struct {
	// path is the archive file.
	path string
}

// errUnsafeEntry means an archive entry would land outside the extraction
// directory.
var errUnsafeEntry = errors.New("unsafe archive entry")

// valid reports whether the archive is non-empty and reads to its end as a
// gzip-compressed tar, like `tar -tzf`.
func (a archive) valid() bool {
	info, err := os.Stat(a.path)
	if err != nil || info.Size() == 0 {
		return false
	}
	return a.walk(func(*tar.Header, io.Reader) error { return nil }) == nil
}

// extract unpacks the archive into dir, which must exist. Entries may not
// escape dir; hard links are refused.
func (a archive) extract(dir string) error {
	return a.walk(func(header *tar.Header, content io.Reader) error {
		target, err := entryPath(dir, header.Name)
		if err != nil {
			return err
		}
		mode := os.FileMode(header.Mode).Perm()
		switch header.Typeflag {
		case tar.TypeDir:
			return os.MkdirAll(target, mode|0o700)
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(file, content); err != nil {
				file.Close()
				return err
			}
			return file.Close()
		case tar.TypeSymlink:
			if filepath.IsAbs(header.Linkname) {
				return fmt.Errorf("%w: %s -> %s", errUnsafeEntry, header.Name, header.Linkname)
			}
			if _, err := entryPath(dir, filepath.Join(filepath.Dir(header.Name), header.Linkname)); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			return os.Symlink(header.Linkname, target)
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			return nil
		}
		return fmt.Errorf("%w: %s has type %q", errUnsafeEntry, header.Name, header.Typeflag)
	})
}

// walk calls visit for every entry of the archive, with the entry's content.
func (a archive) walk(visit func(*tar.Header, io.Reader) error) error {
	file, err := os.Open(a.path)
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	entries := tar.NewReader(compressed)
	for {
		header, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := visit(header, entries); err != nil {
			return err
		}
		if _, err := io.Copy(io.Discard, entries); err != nil {
			return err
		}
	}
}

// entryPath returns where the archive entry name lands under dir, refusing
// absolute names and names that climb out of dir.
func entryPath(dir, name string) (string, error) {
	cleaned := filepath.Clean(name)
	if filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %s", errUnsafeEntry, name)
	}
	return filepath.Join(dir, cleaned), nil
}
