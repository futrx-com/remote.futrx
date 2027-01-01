package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// loadFutrxApp checks the packaged FutrX app against the manifest and records
// the identity of its files. An author tree needs only a valid app.json: its
// server and screens are built when the application is packaged. Source kept
// after the field is removed is ignored in an author tree and refused in a
// package.
func loadFutrxApp(catalog fs.FS, root string, declared *ApplicationFutrxApp, built programs) error {
	packaged := built.commands != nil
	if declared == nil {
		if built.futrxApp != nil {
			return fmt.Errorf("%s requires futrxApp in application.json", applications.FutrxAppBinary)
		}
		if _, err := fs.Stat(catalog, path.Join(root, applications.FutrxAppDir)); packaged && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s/ requires futrxApp in application.json", applications.FutrxAppDir)
		}
		return nil
	}
	if packaged && built.futrxApp == nil {
		return fmt.Errorf("missing %s", applications.FutrxAppBinary)
	}
	files, err := futrxAppFiles(catalog, root, packaged)
	if err != nil {
		return err
	}
	if packaged {
		files["app"] = built.futrxApp
	}
	declared.Build = futrxAppDigest(files)
	return nil
}

// futrxAppFiles reads app.json and, from a package, the built screens. Any
// other packaged file is refused: a release carries no source or data.
func futrxAppFiles(catalog fs.FS, root string, packaged bool) (map[string][]byte, error) {
	dir := path.Join(root, applications.FutrxAppDir)
	info, err := fs.Stat(catalog, path.Join(dir, applications.FutrxAppConfigFile))
	if err != nil {
		return nil, fmt.Errorf("read %s/%s: %w", applications.FutrxAppDir, applications.FutrxAppConfigFile, err)
	}
	if info.Size() > applications.MaxFutrxAppConfigBytes {
		return nil, fmt.Errorf("%s/%s is larger than %d KiB", applications.FutrxAppDir, applications.FutrxAppConfigFile, applications.MaxFutrxAppConfigBytes>>10)
	}
	config, err := fs.ReadFile(catalog, path.Join(dir, applications.FutrxAppConfigFile))
	if err != nil {
		return nil, err
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(config, &settings); err != nil || settings == nil {
		return nil, fmt.Errorf("%s/%s must hold a JSON object", applications.FutrxAppDir, applications.FutrxAppConfigFile)
	}
	files := map[string][]byte{applications.FutrxAppConfigFile: config}
	if !packaged {
		return files, nil
	}
	err = fs.WalkDir(catalog, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		file := strings.TrimPrefix(name, dir+"/")
		if file == applications.FutrxAppConfigFile {
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasPrefix(file, applications.FutrxAppDistDir+"/") {
			return fmt.Errorf("unexpected file %s/%s", applications.FutrxAppDir, file)
		}
		files[file], err = fs.ReadFile(catalog, name)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"index.html", "build.txt", "sw.js", "manifest.webmanifest"} {
		if len(files[path.Join(applications.FutrxAppDistDir, name)]) == 0 {
			return nil, fmt.Errorf("missing %s/%s/%s", applications.FutrxAppDir, applications.FutrxAppDistDir, name)
		}
	}
	return files, nil
}

// futrxAppDigest identifies a set of files by name and content.
func futrxAppDigest(files map[string][]byte) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	digest := sha256.New()
	for _, name := range names {
		writeDigestChunk(digest, name)
		writeDigestChunk(digest, string(files[name]))
	}
	return hex.EncodeToString(digest.Sum(nil))
}
