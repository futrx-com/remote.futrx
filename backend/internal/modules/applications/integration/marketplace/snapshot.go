package marketplace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// Snapshot reads a private, signed staging export from a local directory.
// It never contacts GitHub or falls back to another feed.
type Snapshot struct {
	dir, pin string
	key      []byte
}

// binaryApp describes one executable set. Only distribution uses listing metadata.
type binaryApp struct {
	ID, Version, Name, Description string
	Host                           bool
	Commands                       []string
	Predecessors                   []string
}

// binaryArchive binds an application and architecture to one verified ZIP.
type binaryArchive struct {
	ID, Target, File, SHA256 string
	Size                     int64
}

// snapshotIndex contains the staging metadata used by the local client.
type snapshotIndex struct {
	Format string
	Plan   struct {
		Apps []binaryApp
	}
	Archives []binaryArchive
}

var snapshotHash = regexp.MustCompile("^[0-9a-f]{64}$")
var snapshotVersion = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$")

// NewSnapshot pins both the exact index and its independent signing key.
func NewSnapshot(dir, pin string, key []byte) *Snapshot {
	return &Snapshot{dir: dir, pin: pin, key: key}
}

// Entries verifies the snapshot before selecting the server's target.
func (s *Snapshot) Entries(ctx context.Context) (map[string]service.MarketplaceEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := s.read("index.json", 8<<20)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != s.pin {
		return nil, fmt.Errorf("marketplace snapshot digest mismatch")
	}
	sig, err := s.read("index.json.sig", 1024)
	if err != nil {
		return nil, err
	}
	if err = verifySignature(data, sig, s.key); err != nil {
		return nil, err
	}
	var index snapshotIndex
	if err = json.Unmarshal(data, &index); err != nil {
		return nil, err
	}
	if index.Format != "remote-private-staging/v1" {
		return nil, fmt.Errorf("invalid marketplace snapshot")
	}
	return selectBinaries(index.Plan.Apps, index.Archives, runtime.GOOS+"/"+runtime.GOARCH)
}

// OpenArchive opens only a single local filename. The package store verifies
// its length and digest while streaming it into the staging area.
func (s *Snapshot) OpenArchive(ctx context.Context, release service.MarketplaceRelease) (service.MarketplaceArchive, error) {
	if err := ctx.Err(); err != nil {
		return service.MarketplaceArchive{}, err
	}
	if release.Binary == nil || !filepath.IsLocal(release.URL) || filepath.Base(release.URL) != release.URL {
		return service.MarketplaceArchive{}, fmt.Errorf("invalid snapshot archive")
	}
	f, err := os.OpenInRoot(s.dir, release.URL)
	if err != nil {
		return service.MarketplaceArchive{}, err
	}
	return service.MarketplaceArchive{Body: f, ContentLength: release.Binary.Size}, nil
}

// read bounds the size of each metadata file before decoding.
func (s *Snapshot) read(name string, limit int64) ([]byte, error) {
	f, err := os.OpenInRoot(s.dir, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("snapshot %s too large", name)
	}
	return data, err
}

// selectBinaries validates the entire matrix before selecting this server's release.
func selectBinaries(apps []binaryApp, archives []binaryArchive, target string) (map[string]service.MarketplaceEntry, error) {
	targets := []string{"linux/amd64", "linux/arm64"}
	if len(apps) == 0 || len(archives) != len(apps)*len(targets) {
		return nil, fmt.Errorf("invalid marketplace snapshot")
	}
	entries := make(map[string]service.MarketplaceEntry, len(apps))
	for n, app := range apps {
		if !applications.ValidApplicationID(app.ID) || !snapshotVersion.MatchString(app.Version) || (n > 0 && apps[n-1].ID >= app.ID) || app.Commands == nil {
			return nil, fmt.Errorf("invalid snapshot application %q", app.ID)
		}
		for k, cmd := range app.Commands {
			if !applications.ValidApplicationID(cmd) || (k > 0 && app.Commands[k-1] >= cmd) {
				return nil, fmt.Errorf("invalid snapshot command for %s", app.ID)
			}
		}
		for j, t := range targets {
			a := archives[n*len(targets)+j]
			name := app.ID + "@" + app.Version + "-" + strings.ReplaceAll(t, "/", "-") + ".zip"
			if a.ID != app.ID || a.Target != t || a.File != name || a.Size <= 0 || a.Size > applications.MaxBinaryArchiveBytes || !snapshotHash.MatchString(a.SHA256) {
				return nil, fmt.Errorf("invalid snapshot archive for %s/%s", app.ID, t)
			}
			if t == target {
				release := service.MarketplaceRelease{
					Version: app.Version, SHA256: a.SHA256, URL: name,
					Binary: &applications.BinaryRelease{Target: t, Size: a.Size, Host: app.Host, Commands: app.Commands},
				}
				entries[app.ID] = service.MarketplaceEntry{Name: app.ID, Versions: []service.MarketplaceRelease{release}}
			}
		}
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("unsupported snapshot target %s", target)
	}
	return entries, nil
}
