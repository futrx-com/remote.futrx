package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Where a project keeps its agents' homes on the host, beside its
// workspace; the retired harness's home in it; and the folder of the homes
// of the harnesses that run Codex against another vendor's models, with
// MiniMax's home in it.
const (
	agentHomeDir   = "agent-home"
	oldHomeDir     = "minimax"
	familyHomeDir  = "withcodex"
	vendorHomeDir  = "minimax"
	familyHomeMode = 0o700
)

// agentHomes copies each project's MiniMax home to MiniMax (Codex)'s, with
// its owner and modes, unless MiniMax (Codex) has a home there already.
func (m migration) agentHomes() (string, error) {
	homes, err := filepath.Glob(filepath.Join(m.projectsRoot, "*", agentHomeDir, oldHomeDir))
	if err != nil {
		return "", err
	}
	copied, skipped := 0, 0
	for _, home := range homes {
		info, err := os.Stat(home)
		if err != nil || !info.IsDir() {
			continue
		}
		family := filepath.Join(filepath.Dir(home), familyHomeDir)
		target := filepath.Join(family, vendorHomeDir)
		empty, err := emptyOrMissing(target)
		if err != nil {
			return "", err
		}
		if !empty {
			skipped++
			continue
		}
		copied++
		if m.dryRun {
			continue
		}
		if err := copyHome(home, family, target, info); err != nil {
			return "", err
		}
	}
	if copied == 0 && skipped == 0 {
		return "", nil
	}
	var parts []string
	if copied > 0 {
		parts = append(parts, fmt.Sprintf("%d project home(s) %s", copied, m.verb("copied")))
	}
	if skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d left as they were (MiniMax (Codex) has a home there already)", skipped))
	}
	return strings.Join(parts, ", "), nil
}

// copyHome copies home, described by info, to target in family, creating
// family with home's owner when it is missing.
func copyHome(home, family, target string, info fs.FileInfo) error {
	if _, err := os.Stat(family); errors.Is(err, fs.ErrNotExist) {
		if err := os.Mkdir(family, familyHomeMode); err != nil {
			return err
		}
		if owner, ok := info.Sys().(*syscall.Stat_t); ok {
			if err := os.Chown(family, int(owner.Uid), int(owner.Gid)); err != nil {
				return fmt.Errorf("own %s: %w", family, err)
			}
		}
	} else if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	staging := target + ".migrating"
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	if output, err := exec.Command("cp", "-a", home, staging).CombinedOutput(); err != nil {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("copy %s: %w: %s", home, err, output)
	}
	return os.Rename(staging, target)
}

// emptyOrMissing reports whether the folder at path is empty or missing.
func emptyOrMissing(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}
