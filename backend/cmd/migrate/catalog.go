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

//go:embed releases/*/meta.json releases/*/*.sh releases/*/*/meta.json releases/*/*/*.sh
var releases embed.FS

var migrationID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// migration is one release step. Host and workspace scripts share its ID
// and have separate receipts. A release can contain several such steps.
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
		// Keep existing release IDs immutable when an unreleased minor
		// gains another step. A QA server may already have the first receipt.
		extra, err := fs.Glob(files, path.Join(dir, "*", "meta.json"))
		if err != nil {
			return nil, err
		}
		for _, meta := range append([]string{path.Join(dir, "meta.json")}, extra...) {
			step, err := readStep(files, path.Dir(meta), release)
			if err != nil {
				return nil, err
			}
			if ids[step.id] {
				return nil, fmt.Errorf("%s: repeated migration ID %q", meta, step.id)
			}
			ids[step.id] = true
			if target == nil || release.Compare(target) <= 0 {
				selected = append(selected, step)
			}
		}
	}
	slices.SortStableFunc(selected, func(a, b migration) int { return a.release.Compare(b.release) })
	return selected, nil
}

// readStep loads one release script or a separately tracked step under it.
func readStep(files fs.FS, dir string, release coreversion.Release) (migration, error) {
	meta, err := fs.ReadFile(files, path.Join(dir, "meta.json"))
	if err != nil {
		return migration{}, err
	}
	var manifest struct {
		ID      string `json:"id"`
		Offline bool   `json:"offline"`
	}
	if err := json.Unmarshal(meta, &manifest); err != nil {
		return migration{}, fmt.Errorf("%s/meta.json: %w", dir, err)
	}
	if !migrationID.MatchString(manifest.ID) {
		return migration{}, fmt.Errorf("%s: invalid migration ID %q", dir, manifest.ID)
	}
	script, err := optionalScript(files, path.Join(dir, "migrate.sh"))
	if err != nil {
		return migration{}, err
	}
	host, err := optionalScript(files, path.Join(dir, "host.sh"))
	if err != nil {
		return migration{}, err
	}
	if manifest.Offline && host == "" {
		return migration{}, fmt.Errorf("%s: offline requires host.sh", dir)
	}
	if script == "" && host == "" {
		return migration{}, fmt.Errorf("%s: needs migrate.sh, host.sh, or both", dir)
	}
	// Host scripts run from the infrastructure updater, which every minor
	// release goes through. A patch deployment never runs them.
	if host != "" && release[2] != 0 {
		return migration{}, fmt.Errorf("%s: host.sh may ship only in a MAJOR.MINOR.0 release", dir)
	}
	return migration{release: release, id: manifest.ID, script: script, host: host, offline: manifest.Offline}, nil
}

func optionalScript(files fs.FS, name string) (string, error) {
	data, err := fs.ReadFile(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}
