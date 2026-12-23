package storage

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// BinaryReceipt binds the admitted package layout to the bytes extracted at
// admission. The server owns this marker just like the replacement history.
type BinaryReceipt struct {
	Release applications.BinaryRelease
	Hashes  map[string]string
}

// recordBinaries records hashes for signed releases and local admin uploads.
// The archive reader strips any attempt to supply the marker in the ZIP.
func recordBinaries(dir string, release applications.BinaryRelease) error {
	receipt := BinaryReceipt{Release: release, Hashes: map[string]string{}}
	tree := os.DirFS(dir)
	err := fs.WalkDir(tree, "bin", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		f, err := tree.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		receipt.Hashes[name] = fmt.Sprintf("%x", h.Sum(nil))
		return nil
	})
	if err != nil {
		return err
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, applications.BinaryMarkerFile), data, 0600)
}
