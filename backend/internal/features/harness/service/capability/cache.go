package capability

import (
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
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

// load returns a copy of the unexpired catalogs stored under key and true. An
// expired entry is deleted and, like a missing one, reported as false.
func (c *catalogCache) load(key string) ([]service.Capabilities, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || !c.now().Before(entry.expiresAt) {
		delete(c.entries, key)
		return nil, false
	}
	return cloneCapabilities(entry.result), true
}

// store saves a copy of result under key, replacing any previous entry, with an
// expiry chosen by ttl.
func (c *catalogCache) store(key string, result []service.Capabilities) {
	c.storeFor(key, result, c.ttl(result))
}

// storeFor saves a copy of result under key, replacing any previous entry,
// for ttl.
func (c *catalogCache) storeFor(key string, result []service.Capabilities, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = catalogCacheEntry{
		expiresAt: c.now().Add(ttl),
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
