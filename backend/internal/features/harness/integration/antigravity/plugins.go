package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// plugin is one entry of `agy plugin list --json`, as agy 1.5.29 prints it.
type plugin struct {
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	Version string   `json:"version"`
	Source  string   `json:"source"`
	Path    string   `json:"path"`
	Skills  []string `json:"skills"`
}

// listPlugins runs `agy plugin list --json` on machine and decodes it.
func listPlugins(ctx context.Context, machine adapter.Machine) ([]plugin, error) {
	if machine == nil {
		return nil, fmt.Errorf("antigravity plugins: nowhere to run agy")
	}
	output, err := machine.Output(ctx, "plugin", "list", "--json")
	if err != nil {
		return nil, err
	}
	var plugins []plugin
	if err := json.Unmarshal(output, &plugins); err != nil {
		return nil, fmt.Errorf("decode agy plugin list: %w", err)
	}
	return plugins, nil
}

// installedPlugin returns the plugin an install of source added: the one in
// after and not in before, or else the one named like source (its name
// before "@", or the last part of its path or URL without ".zip").
func installedPlugin(before, after []plugin, source string) (plugin, bool) {
	known := map[string]bool{}
	for _, entry := range before {
		known[entry.Name] = true
	}
	var added []plugin
	for _, entry := range after {
		if !known[entry.Name] {
			added = append(added, entry)
		}
	}
	if len(added) == 1 {
		return added[0], true
	}
	name, _, _ := strings.Cut(source, "@")
	name = strings.TrimSuffix(path.Base(strings.TrimRight(name, "/")), ".zip")
	index := slices.IndexFunc(after, func(entry plugin) bool { return entry.Name == name })
	if index < 0 {
		return plugin{}, false
	}
	return after[index], true
}

// extension returns p as an adapter.Extension.
func (p plugin) extension() adapter.Extension {
	return adapter.Extension{
		Kind: adapter.ExtensionPlugin, ID: p.Name, Label: p.Name,
		Version: p.Version, Source: p.Source, Enabled: p.Enabled,
	}
}
