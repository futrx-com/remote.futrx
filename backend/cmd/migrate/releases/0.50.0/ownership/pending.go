// Package ownership completes the 0.50.0 migration for instances whose
// containers may be unavailable during the offline package exchange.
package ownership

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// File contains only the expected identity. An empty build denotes a skill.
type File struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Build  string `json:"build,omitempty"`
}

//go:embed adopt.sh
var adopt string

// Bind records to the old installation, never a container name (which can
// change on restore). No user-controlled identifier becomes a path component.
func record(store string, inst applications.Instance) string {
	identity := []string{inst.ID, inst.ApplicationID, inst.ApplicationVersion, inst.ContainerBuildVersion, string(inst.Scope), inst.ProjectID}
	key := sha256.Sum256([]byte(strings.Join(identity, "\x00")))
	return filepath.Join(store, "pending-ownership", fmt.Sprintf("%x.json", key))
}

// Stage writes a data-only record beside the staged packages. The release
// inventory and platform selection stay in the offline CLI.
func Stage(store string, inst applications.Instance, files []File) error {
	if len(files) == 0 {
		return nil
	}
	name := record(store, inst)
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return err
	}
	if err = storage.ReplaceFile(name, raw, 0600); err != nil {
		return err
	}
	return storage.SyncDir(filepath.Dir(name))
}

// Pending finishes the conversion before ordinary file checks. If any file
// conflicts, leave the plan for retry. The script never renews a receipt.
func Pending(dataDir string, runner lxd.Runner) func(context.Context, applications.Instance) error {
	store := filepath.Join(dataDir, applications.PackageStoreDir)
	return func(ctx context.Context, inst applications.Instance) error {
		name := record(store, inst)
		raw, err := os.ReadFile(name)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		var files []File
		if err = json.Unmarshal(raw, &files); err != nil {
			return fmt.Errorf("read pending ownership for %s: %w", inst.ApplicationID, err)
		}
		for _, file := range files {
			if err := verify(ctx, runner, inst, file); err != nil {
				return err
			}
		}
		return os.Remove(name)
	}
}

func verify(ctx context.Context, runner lxd.Runner, inst applications.Instance, f File) error {
	if !applications.ValidApplicationID(inst.ApplicationID) || inst.ContainerName == "" {
		return errors.New("invalid application migration target")
	}
	kind, root, base := "commands", "/usr/local/bin", applications.ContainerBuildMarkerDir+"/"+inst.ApplicationID
	if f.Build == "" {
		if inst.Scope != applications.ScopeProject || inst.ManagedSkills {
			return errors.New("unexpected pending skill")
		}
		kind, root, base = "skills", applications.ContainerSkillsRoot, "/workspace/.agents/.remote-"+inst.ApplicationID
	} else if f.Build != inst.ContainerBuildVersion {
		return errors.New("unexpected pending command build")
	}
	ctx, cancel := context.WithTimeout(ctx, applications.ContainerControlTimeout)
	defer cancel()
	out, err := runner.Run(ctx, "exec", inst.ContainerName, "--", "bash", "-c", adopt, "adopt", base, kind, root, f.Name, f.SHA256, f.Build)
	if err != nil {
		return fmt.Errorf("migrate ownership of %s for %s: %w: %s", f.Name, inst.ApplicationID, err, strings.TrimSpace(out))
	}
	return nil
}
