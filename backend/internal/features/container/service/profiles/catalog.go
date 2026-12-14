// Package profiles owns the immutable agent-profile catalog consumed by
// container application services and adapters.
package profiles

import harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"

// Source exposes defensive snapshots of the configured agent profiles.
type Source interface {
	Snapshot() []harnessprovisioning.Profile
}

// Catalog is an immutable, defensively copied profile source.
type Catalog struct {
	profiles []harnessprovisioning.Profile
}

// NewCatalog returns a Catalog holding a deep copy of the configured profiles,
// so later changes to configured do not affect it.
func NewCatalog(configured []harnessprovisioning.Profile) *Catalog {
	return &Catalog{profiles: clone(configured)}
}

// Snapshot returns a deep copy of the catalog's profiles that callers may
// modify freely.
func (c *Catalog) Snapshot() []harnessprovisioning.Profile {
	return clone(c.profiles)
}

// clone returns a new slice holding a deep copy of each profile.
func clone(profiles []harnessprovisioning.Profile) []harnessprovisioning.Profile {
	out := make([]harnessprovisioning.Profile, len(profiles))
	for index := range profiles {
		out[index] = profiles[index].Clone()
	}
	return out
}
