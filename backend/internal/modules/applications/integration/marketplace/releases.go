package marketplace

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// binaryApp describes one executable set.
type binaryApp struct {
	ID, Version, Name, Description string
	Host                           bool
	FutrxApp                       bool
	Commands                       []string
	Predecessors                   []string
}

// binaryArchive binds an application and architecture to one verified ZIP.
type binaryArchive struct {
	ID, Target, File, SHA256 string
	Size                     int64
}

var catalogHash = regexp.MustCompile("^[0-9a-f]{64}$")
var catalogVersion = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$")

// selectBinaries validates the entire matrix before selecting this server's release.
func selectBinaries(apps []binaryApp, archives []binaryArchive, target string) (map[string]service.MarketplaceEntry, error) {
	targets := []string{"linux/amd64", "linux/arm64"}
	if len(apps) == 0 || len(archives) != len(apps)*len(targets) {
		return nil, fmt.Errorf("invalid marketplace catalog")
	}
	entries := make(map[string]service.MarketplaceEntry, len(apps))
	for n, app := range apps {
		if !applications.ValidApplicationID(app.ID) || !catalogVersion.MatchString(app.Version) || (n > 0 && apps[n-1].ID >= app.ID) || app.Commands == nil {
			return nil, fmt.Errorf("invalid catalog application %q", app.ID)
		}
		for k, cmd := range app.Commands {
			if !applications.ValidApplicationID(cmd) || (k > 0 && app.Commands[k-1] >= cmd) {
				return nil, fmt.Errorf("invalid catalog command for %s", app.ID)
			}
		}
		for j, t := range targets {
			a := archives[n*len(targets)+j]
			name := app.ID + "@" + app.Version + "-" + strings.ReplaceAll(t, "/", "-") + ".zip"
			if a.ID != app.ID || a.Target != t || a.File != name || a.Size <= 0 || a.Size > applications.MaxBinaryArchiveBytes || !catalogHash.MatchString(a.SHA256) {
				return nil, fmt.Errorf("invalid catalog archive for %s/%s", app.ID, t)
			}
			if t == target {
				release := service.MarketplaceRelease{
					Version: app.Version, SHA256: a.SHA256,
					Binary: &applications.BinaryRelease{Target: t, Size: a.Size, Host: app.Host, FutrxApp: app.FutrxApp, Commands: app.Commands},
				}
				entries[app.ID] = service.MarketplaceEntry{Name: app.ID, Versions: []service.MarketplaceRelease{release}}
			}
		}
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("unsupported catalog target %s", target)
	}
	return entries, nil
}
