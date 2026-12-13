// Package skillfolders reads skills from folders on the server's disk, for
// the harness feature's skills catalog.
package skillfolders

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/skills"
)

// Scanner reads the SKILL.md files under a folder on the server.
type Scanner struct{}

var _ skills.Scanner = Scanner{}

// Scan returns the skills under folder: each SKILL.md below it, at any
// depth and through linked folders, outside hidden folders such as a CLI's
// bundled .system skills. A skill's command is its folder's name, and its
// name the SKILL.md's, or else the command. A missing folder holds none,
// and a SKILL.md that cannot be read is skipped.
func (Scanner) Scan(ctx context.Context, folder service.SkillFolder) ([]service.Skill, error) {
	root, err := filepath.EvalSymlinks(folder.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read skills folder %s: %w", folder.Path, err)
	}
	var found []service.Skill
	visit := func(file string) {
		if skill, ok := readSkill(file, folder.Source); ok {
			found = append(found, skill)
		}
	}
	err = filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch {
		case current != root && strings.HasPrefix(entry.Name(), "."):
			if entry.IsDir() {
				return filepath.SkipDir
			}
		case entry.Type()&fs.ModeSymlink != 0 && entry.Name() != skills.FileName:
			// A linked skill folder, as a CLI's home may hold.
			visit(filepath.Join(current, skills.FileName))
		case entry.Name() == skills.FileName && !entry.IsDir():
			visit(current)
		}
		return nil
	})
	return found, err
}

// readSkill returns the skill whose SKILL.md is file, from source, and
// false when file cannot be read or names no skill.
func readSkill(file, source string) (service.Skill, bool) {
	handle, err := os.Open(file)
	if err != nil {
		return service.Skill{}, false
	}
	defer handle.Close()
	content, err := io.ReadAll(io.LimitReader(handle, skills.MaxFileBytes))
	if err != nil {
		return service.Skill{}, false
	}
	command := strings.TrimSpace(filepath.Base(filepath.Dir(file)))
	name, description := skills.Parse(content)
	if name == "" {
		name = command
	}
	if name == "" {
		return service.Skill{}, false
	}
	return service.Skill{Name: name, Command: command, Description: description, Source: source}, true
}
