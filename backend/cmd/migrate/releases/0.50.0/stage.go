package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/migrate/releases/0.50.0/ownership"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// stageOwnership uses the release installed in each instance. Stopped
// projects may lag behind the last source package on the host.
func stageOwnership(ctx context.Context, dataDir, staged string, old []legacyPackage) error {
	converting := make(map[string]bool, len(old))
	for _, pkg := range old {
		converting[pkg.ID] = true
	}
	root, err := os.OpenRoot(filepath.Join(dataDir, applications.StoreDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	paths := []string{applications.StoreGlobalFile}
	entries, err := fs.ReadDir(root.FS(), applications.StoreProjectsDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			paths = append(paths, filepath.Join(applications.StoreProjectsDir, e.Name()))
		}
	}
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := root.ReadFile(path)
		if path == applications.StoreGlobalFile && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if len(raw) == 0 {
			continue
		}
		var instances map[string]applications.Instance
		if err := json.Unmarshal(raw, &instances); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		for _, inst := range instances {
			if converting[inst.ApplicationID] {
				if err := ownership.Stage(staged, inst, instanceFiles(inst)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func instanceFiles(inst applications.Instance) []ownership.File {
	var files []ownership.File
	for _, f := range legacyFiles(inst.ApplicationID, inst.ApplicationVersion) {
		digest := f.sha256
		if f.build == "" {
			if inst.Scope != applications.ScopeProject || inst.ManagedSkills {
				continue
			}
		} else {
			if inst.ContainerBuildVersion != f.build {
				continue
			}
			if runtime.GOARCH == "arm64" {
				digest = f.arm64
			}
		}
		files = append(files, ownership.File{Name: f.name, SHA256: digest, Build: f.build})
	}
	return files
}
