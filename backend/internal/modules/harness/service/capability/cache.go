package capability

import (
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// catalogCache is the shared freshness boundary for every web client. Entries
// are keyed by the host or by project ID plus container name and expire lazily
// on the next read. The cache is intentionally process-local: restarting or
// deploying the backend forces one fresh discovery per requested environment.
type catalogCache struct {
	mu          sync.Mutex
	now         func() time.Time
	liveTTL     time.Duration
	degradedTTL time.Duration
	entries     map[string]catalogCacheEntry
}

// catalogCacheEntry is one cached discovery result and the time after which
// load treats it as missing.
type catalogCacheEntry struct {
	expiresAt time.Time
	result    []service.Capabilities
}

// newCatalogCache returns an empty cache that keeps fully live catalogs for
// liveTTL and degraded ones for degradedTTL, measured on the wall clock.
func newCatalogCache(liveTTL, degradedTTL time.Duration) *catalogCache {
	return &catalogCache{
		now:         time.Now,
		liveTTL:     liveTTL,
		degradedTTL: degradedTTL,
		entries:     make(map[string]catalogCacheEntry),
	}
}

// load returns unexpired catalogs and reports whether all are reusable.
// A partial hit lets the next read retry only providers with busy logins.
func (c *catalogCache) load(key string) (catalogCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || !c.now().Before(entry.expiresAt) {
		delete(c.entries, key)
		return catalogCacheEntry{}, false
	}
	entry.result = cloneCapabilities(entry.result)
	for _, caps := range entry.result {
		if caps.RefreshPending {
			return entry, false
		}
	}
	return entry, true
}

// store replaces a scope without extending the life of any reused catalogs.
func (c *catalogCache) store(key string, result []service.Capabilities, ttl time.Duration, previousExpiry time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Old grant revisions will never be looked up again.
	now := c.now()
	for k, entry := range c.entries {
		if !now.Before(entry.expiresAt) {
			delete(c.entries, k)
		}
	}
	expiresAt := now.Add(ttl)
	if !previousExpiry.IsZero() && previousExpiry.Before(expiresAt) {
		expiresAt = previousExpiry
	}
	c.entries[key] = catalogCacheEntry{
		expiresAt: expiresAt,
		result:    cloneCapabilities(result),
	}
}

// ttl returns the degraded TTL if any provider catalog in result did not come
// from a live probe or carries a warning, and the live TTL otherwise.
func (c *catalogCache) ttl(result []service.Capabilities) time.Duration {
	for _, capabilities := range result {
		if capabilities.Source != service.CapabilitySourceLive || capabilities.Warning != "" {
			return c.degradedTTL
		}
	}
	return c.liveTTL
}
