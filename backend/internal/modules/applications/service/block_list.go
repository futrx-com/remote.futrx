package service

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// blockList holds the marketplace's last verified block list and answers
// whether a release may run here. It starts from the list saved by an earlier
// run and keeps it until a newer one is verified, so an unreachable
// marketplace never lifts a block.
type blockList struct {
	client   Marketplace
	store    BlockedReleaseStore
	mu       sync.RWMutex
	releases []applications.BlockedRelease
	// saved is false while the store may hold another list than releases.
	saved bool
}

// newBlockList starts from the saved list. One that cannot be read is
// reported and replaced by the next verified list.
func newBlockList(client Marketplace, store BlockedReleaseStore) *blockList {
	b := &blockList{client: client, store: store}
	if store != nil {
		releases, err := store.Load()
		if err != nil {
			log.Printf("applications: read saved block list: %v", err)
		}
		b.releases, b.saved = releases, err == nil
	}
	return b
}

// refresh replaces the list with the marketplace's current one and saves it.
// On an error the previous list stays in force.
func (b *blockList) refresh(ctx context.Context) error {
	if b.client == nil {
		return nil
	}
	releases, err := b.client.Blocked(ctx)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.saved = b.saved && slices.EqualFunc(b.releases, releases, sameBlockedRelease)
	b.releases = releases
	if b.store == nil || b.saved {
		return nil
	}
	if err := b.store.Save(releases); err != nil {
		log.Printf("applications: save block list: %v", err)
		return nil
	}
	b.saved = true
	return nil
}

// reason returns why version of application id is blocked, or "" when it is
// not.
func (b *blockList) reason(id, version string) string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	index := slices.IndexFunc(b.releases, func(release applications.BlockedRelease) bool { return release.Covers(id, version) })
	if index < 0 {
		return ""
	}
	if reason := b.releases[index].Reason; reason != "" {
		return reason
	}
	return applications.DefaultBlockReason
}

// applicationReason is reason for a catalog entry. Only marketplace releases
// can be blocked: base entries and private uploads never came from there.
func (b *blockList) applicationReason(application Application) string {
	if !fromMarketplace(application) {
		return ""
	}
	return b.reason(application.ID, application.Version)
}

// check returns applications.ErrBlocked with the reason when application may
// not be installed or started.
func (b *blockList) check(application Application) error {
	return blockedError(b.applicationReason(application))
}

// halts reports whether nothing of an installed copy may keep running: its
// application is blocked, or its container still holds a blocked release that
// a failed or pending upgrade left behind.
func (b *blockList) halts(inst applications.Instance, application Application) bool {
	if b.applicationReason(application) != "" {
		return true
	}
	return fromMarketplace(application) && inst.Status != applications.StatusRunning &&
		b.reason(application.ID, inst.ApplicationVersion) != ""
}

// sameBlockedRelease reports whether two entries block the same for the same
// reason.
func sameBlockedRelease(a, b applications.BlockedRelease) bool {
	return a.ID == b.ID && a.Reason == b.Reason && slices.Equal(a.Versions, b.Versions)
}

// blockedError is applications.ErrBlocked with its reason, or nil without one.
func blockedError(reason string) error {
	if reason == "" {
		return nil
	}
	return fmt.Errorf("%w: %s", applications.ErrBlocked, reason)
}

// fromMarketplace reports whether a catalog entry is a marketplace release.
func fromMarketplace(application Application) bool {
	return !application.Private && application.Source != applications.SourceBuiltin
}
