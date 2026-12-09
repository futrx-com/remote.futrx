package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/version"
)

//go:embed releases
var releases embed.FS

var migrationID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type migration struct {
	release version.Release
	id      string
	script  string
}

func catalog(files fs.FS, target version.Release) ([]migration, error) {
	entries, err := fs.ReadDir(files, "releases")
	if err != nil {
		return nil, err
	}
	var selected []migration
	ids := make(map[string]bool)
	for _, entry := range entries {
		release, ok := version.ParseRelease(entry.Name())
		if !entry.IsDir() || !ok || len(release) != 3 || entry.Name() != release.String() {
			return nil, fmt.Errorf("invalid migration release folder %q", entry.Name())
		}
		dir := path.Join("releases", entry.Name())
		meta, err := fs.ReadFile(files, path.Join(dir, "meta.json"))
		if err != nil {
			return nil, err
		}
		var manifest struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(meta, &manifest); err != nil {
			return nil, fmt.Errorf("%s/meta.json: %w", dir, err)
		}
		if !migrationID.MatchString(manifest.ID) || ids[manifest.ID] {
			return nil, fmt.Errorf("%s: invalid or repeated migration ID %q", dir, manifest.ID)
		}
		ids[manifest.ID] = true
		script, err := fs.ReadFile(files, path.Join(dir, "migrate.sh"))
		if err != nil {
			return nil, err
		}
		if release.Compare(target) <= 0 {
			selected = append(selected, migration{release, manifest.ID, string(script)})
		}
	}
	slices.SortFunc(selected, func(a, b migration) int { return a.release.Compare(b.release) })
	return selected, nil
}
