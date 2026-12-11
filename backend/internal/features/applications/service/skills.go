package service

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// skillNamePattern keeps a skill to one path component. These names become
// directories inside a project's workspace, so nothing else is accepted.
var skillNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// loadApplicationSkills lists the skills an application ships, in a stable order. A missing
// skills/ directory is not an error: most applications ship none.
func loadApplicationSkills(fsys fs.FS, root string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !skillNamePattern.MatchString(entry.Name()) {
			return nil, fmt.Errorf("skill %q: name must be lowercase words joined by hyphens", entry.Name())
		}
		if _, err = fs.Stat(fsys, path.Join(root, entry.Name(), applications.SkillFile)); err != nil {
			return nil, fmt.Errorf("skill %q: missing %s", entry.Name(), applications.SkillFile)
		}
		names = append(names, entry.Name())
	}
	if len(names) == 0 {
		return nil, nil
	}
	sort.Strings(names)
	return names, nil
}

// readSkill returns the SKILL.md application ships under the given name in
// catalog. Only names the catalog already validated are readable, so a caller
// cannot reach outside the application's own skills directory.
func readSkill(catalog fs.FS, application Application, name string) ([]byte, bool) {
	for _, shipped := range application.Skills {
		if shipped != name {
			continue
		}
		body, err := fs.ReadFile(catalog, path.Join(applications.CatalogDir, application.ID, applications.SkillsDir, name, applications.SkillFile))
		if err != nil {
			return nil, false
		}
		return body, true
	}
	return nil, false
}
