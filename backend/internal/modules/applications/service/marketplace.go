package service

import (
	"context"
	"fmt"
	"io"
	"slices"
	"sort"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// marketplace lists the applications published in the signed release index
// and installs or updates them from it.
type marketplace struct {
	client    Marketplace
	inventory *inventory
	packages  *packageManager
	upgrades  *upgrader
}

// MarketplaceListing is one published application as the marketplace page
// shows it: its latest release and what this server has of it.
type MarketplaceListing struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Version      string `json:"version"`
	LocalVersion string `json:"localVersion,omitempty"`
	Available    bool   `json:"available"`
	Update       bool   `json:"update"`
	Installed    bool   `json:"installed"`
	// Blocked says why this release cannot be added or updated to.
	Blocked string `json:"blocked,omitempty"`
}

// MarketplaceEntry holds the explicit predecessor labels followed by the
// current release for this platform.
type MarketplaceEntry struct {
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Versions    []MarketplaceRelease `json:"versions"`
}

// MarketplaceRelease describes a version. Only the current release needs a
// downloadable archive. Predecessors carry version labels for upgrade checks.
type MarketplaceRelease struct {
	Version string                      `json:"version"`
	SHA256  string                      `json:"sha256"`
	URL     string                      `json:"url"`
	Binary  *applications.BinaryRelease `json:"-"`
}

// MarketplaceArchive is an opened release download.
type MarketplaceArchive struct {
	Body          io.ReadCloser
	ContentLength int64
}

// listings lists every published application with what this server has of it.
func (m *marketplace) listings(ctx context.Context) ([]MarketplaceListing, error) {
	if m.client == nil {
		return nil, applications.ErrMarketplaceUnavailable
	}
	entries, err := m.client.Entries(ctx)
	if err != nil {
		return nil, err
	}
	if err := m.inventory.blocks.refresh(ctx); err != nil {
		return nil, err
	}
	instances, err := m.inventory.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]MarketplaceListing, 0, len(entries))
	for id, entry := range entries {
		local, exists := m.inventory.registry.Get(id)
		if local.Private {
			continue
		}
		row := MarketplaceListing{
			ID: id, Name: entry.Name, Description: entry.Description, Version: entry.Latest().Version,
			LocalVersion: local.Version, Available: !exists, Update: exists && entry.Updates(local.Version),
		}
		for _, instance := range instances {
			if instance.ApplicationID != id {
				continue
			}
			row.Installed = true
			if local.Version == row.Version && needsMarketplaceRetry(instance, local) {
				row.Update = true
			}
		}
		if row.Blocked = m.inventory.blocks.reason(id, row.Version); row.Blocked != "" {
			row.Available, row.Update = false, false
		}
		list = append(list, row)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// apply selects all download inputs server-side from the verified index.
func (m *marketplace) apply(ctx context.Context, id, version, actor string) (PackageView, error) {
	if m.packages.catalog == nil {
		return PackageView{}, applications.ErrPackagesUnavailable
	}
	if m.client == nil {
		return PackageView{}, applications.ErrMarketplaceUnavailable
	}
	entries, err := m.client.Entries(ctx)
	if err != nil {
		return PackageView{}, err
	}
	if err := m.inventory.blocks.refresh(ctx); err != nil {
		return PackageView{}, err
	}
	if err := blockedError(m.inventory.blocks.reason(id, version)); err != nil {
		return PackageView{}, err
	}
	entry, ok := entries[id]
	if !ok {
		return PackageView{}, applications.ErrUnknownApplication
	}
	latest := entry.Latest()
	if version != latest.Version {
		return PackageView{}, fmt.Errorf("%w: release changed; refresh the catalog", applications.ErrInvalidState)
	}
	m.packages.writes.Lock()
	defer m.packages.writes.Unlock()
	if local, exists := m.inventory.registry.Get(id); exists {
		if local.Private {
			return PackageView{}, errPackageReserved(id)
		}
		if local.Version == version {
			instances, err := m.inventory.store.ListAll(ctx)
			if err != nil {
				return PackageView{}, err
			}
			result := PackageView{Package: applications.Package{ID: id, Name: local.Name, Version: version}}
			for _, instance := range instances {
				if needsMarketplaceRetry(instance, local) {
					if outcome, attempted := m.upgrades.instance(ctx, id, instance.ID); attempted {
						result.Upgraded = append(result.Upgraded, outcome)
					}
				}
			}
			return result, nil
		}
		if !entry.Updates(local.Version) {
			return PackageView{}, fmt.Errorf("%w: no newer published release for %s", applications.ErrInvalidState, id)
		}
	}
	archive, err := m.client.OpenArchive(ctx, latest)
	if err != nil {
		return PackageView{}, err
	}
	defer archive.Body.Close()
	return m.packages.store(ctx, applications.PackageUpload{
		Archive: archive.Body, ContentLength: archive.ContentLength, ExpectedSHA256: latest.SHA256, Filename: id + "-" + version + ".zip", Actor: actor,
		Binary: latest.Binary, ReleaseID: id, ReleaseVersion: version, Predecessors: entry.Predecessors(),
	})
}

// Latest returns the final entry, which the catalog loader reserves for the
// current release. Version labels are opaque.
func (e MarketplaceEntry) Latest() MarketplaceRelease { return e.Versions[len(e.Versions)-1] }

// Predecessors lists the versions authorized to upgrade to the current
// release.
func (e MarketplaceEntry) Predecessors() []string {
	var versions []string
	for _, v := range e.Versions[:len(e.Versions)-1] {
		versions = append(versions, v.Version)
	}
	return versions
}

// Updates reports whether the latest release supersedes the local version.
func (e MarketplaceEntry) Updates(local string) bool {
	return slices.Contains(e.Predecessors(), local)
}

// needsMarketplaceRetry reports whether a copy of app should be brought to the
// current catalog version again. A stopped copy converges on start. A failed
// or interrupted upgrade to the current catalog version can be retried without
// downloading the archive again.
func needsMarketplaceRetry(instance applications.Instance, app Application) bool {
	return instance.ApplicationID == app.ID && (instance.Status == applications.StatusRunning || instance.Status == applications.StatusError) && needsUpgrade(instance, app)
}
