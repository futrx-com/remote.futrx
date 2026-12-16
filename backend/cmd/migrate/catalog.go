package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"

	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
)

//go:embed releases/*/meta.json releases/*/*.sh
var releases embed.FS

var migrationID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// migration is one release folder. A folder carries a workspace script
// (migrate.sh, run inside every project container), a host script (host.sh, run
// once on the server), or both; they share the folder's ID and receipts are kept
// per scope.
type migration struct {
	release coreversion.Release
	id      string
	script  string
	host    string
	offline bool
}

// catalog reads every release folder and returns those through target, in
// release order. A nil target selects every folder: an untagged build carries
// all of the code its scripts prepare for.
func catalog(files fs.FS, target coreversion.Release) ([]migration, error) {
	entries, err := fs.ReadDir(files, "releases")
	if err != nil {
		return nil, err
	}
	var selected []migration
	ids := make(map[string]bool)
	for _, entry := range entries {
		release, ok := coreversion.ParseRelease(entry.Name())
		if !entry.IsDir() || !ok || len(release) != 3 || entry.Name() != release.String() {
			return nil, fmt.Errorf("invalid migration release folder %q", entry.Name())
		}
		dir := path.Join("releases", entry.Name())
		meta, err := fs.ReadFile(files, path.Join(dir, "meta.json"))
		if err != nil {
			return nil, err
		}
		var manifest struct {
			ID      string `json:"id"`
			Offline bool   `json:"offline"`
		}
		if err := json.Unmarshal(meta, &manifest); err != nil {
			return nil, fmt.Errorf("%s/meta.json: %w", dir, err)
		}
		if !migrationID.MatchString(manifest.ID) || ids[manifest.ID] {
			return nil, fmt.Errorf("%s: invalid or repeated migration ID %q", dir, manifest.ID)
		}
		ids[manifest.ID] = true
		script, err := optionalScript(files, path.Join(dir, "migrate.sh"))
		if err != nil {
			return nil, err
		}
		host, err := optionalScript(files, path.Join(dir, "host.sh"))
		if err != nil {
			return nil, err
		}
		if manifest.Offline && host == "" {
			return nil, fmt.Errorf("%s: offline requires host.sh", dir)
		}
		if script == "" && host == "" {
			return nil, fmt.Errorf("%s: needs migrate.sh, host.sh, or both", dir)
		}
		// Host scripts run from the infrastructure updater, which every minor
		// release goes through. A patch deployment never runs them.
		if host != "" && release[2] != 0 {
			return nil, fmt.Errorf("%s: host.sh may ship only in a MAJOR.MINOR.0 release", dir)
		}
		if target == nil || release.Compare(target) <= 0 {
			selected = append(selected, migration{release: release, id: manifest.ID, script: script, host: host, offline: manifest.Offline})
		}
	}
	slices.SortFunc(selected, func(a, b migration) int { return a.release.Compare(b.release) })
	return selected, nil
}

func optionalScript(files fs.FS, name string) (string, error) {
	data, err := fs.ReadFile(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}
