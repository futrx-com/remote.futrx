package applications

import (
	"context"
	"fmt"
	"sort"
)

type MarketplaceListing struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Version      string `json:"version"`
	LocalVersion string `json:"localVersion,omitempty"`
	Available    bool   `json:"available"`
	Update       bool   `json:"update"`
	Installed    bool   `json:"installed"`
}

// A stopped copy converges on start. A failed or interrupted upgrade to the
// current catalog version can be retried without downloading the archive again.
func needsMarketplaceRetry(instance Instance, app Application) bool {
	return instance.ApplicationID == app.ID && (instance.Status == StatusRunning || instance.Status == StatusError) && needsUpgrade(instance, app)
}

func (s *Service) Marketplace(ctx context.Context) ([]MarketplaceListing, error) {
	entries, err := s.marketplace.Entries(ctx)
	if err != nil {
		return nil, err
	}
	instances, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]MarketplaceListing, 0, len(entries))
	for id, entry := range entries {
		local, exists := s.registry.Get(id)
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
		list = append(list, row)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// ApplyMarketplace selects all download inputs server-side from the verified index.
func (s *Service) ApplyMarketplace(ctx context.Context, id, version, actor string) (PackageView, error) {
	if s.packages == nil {
		return PackageView{}, ErrPackagesUnavailable
	}
	entries, err := s.marketplace.Entries(ctx)
	if err != nil {
		return PackageView{}, err
	}
	entry, ok := entries[id]
	if !ok {
		return PackageView{}, ErrUnknownApplication
	}
	latest := entry.Latest()
	if version != latest.Version {
		return PackageView{}, fmt.Errorf("%w: release changed; refresh the catalog", ErrInvalidState)
	}
	s.packageWrites.Lock()
	defer s.packageWrites.Unlock()
	if local, exists := s.registry.Get(id); exists {
		if local.Version == version {
			instances, err := s.store.ListAll(ctx)
			if err != nil {
				return PackageView{}, err
			}
			result := PackageView{Package: Package{ID: id, Name: local.Name, Version: version}}
			for _, instance := range instances {
				if needsMarketplaceRetry(instance, local) {
					if outcome, attempted := s.upgradeInstance(ctx, id, instance.ID); attempted {
						result.Upgraded = append(result.Upgraded, outcome)
					}
				}
			}
			return result, nil
		}
		if !entry.Updates(local.Version) {
			return PackageView{}, fmt.Errorf("%w: no newer published release for %s", ErrInvalidState, id)
		}
	}
	archive, err := latest.OpenArchive(ctx)
	if err != nil {
		return PackageView{}, err
	}
	defer archive.Body.Close()
	return s.storePackage(ctx, PackageUpload{
		Archive: archive.Body, ContentLength: archive.ContentLength, ExpectedSHA256: latest.SHA256, Filename: id + "-" + version + ".zip", Actor: actor,
		ReleaseID: id, ReleaseVersion: version, Predecessors: entry.Predecessors(),
	})
}
