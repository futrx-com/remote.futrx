package withclaude

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/vendors"
)

// offeredModels gives the models a vendor offers each key: the ones its
// model list names, read with client at most once per offeredModelsTTL a
// key, or once per offeredModelsRetry after a failed read, or the
// catalog's models when the vendor has no list, the key is empty, or the
// list cannot be read. It remembers every model a list named, so a run's
// model keeps its context window between preparing the run and launching
// it.
type offeredModels struct {
	vendor vendor
	client *http.Client

	mu    sync.Mutex
	lists map[string]offeredList
	named map[string]vendors.Model
}

// offeredList is the models one key was offered, nil after a failed read,
// and when to read them again.
type offeredList struct {
	models []vendors.Model
	until  time.Time
}

// newOfferedModels returns the offered models of v, read with client.
func newOfferedModels(v vendor, client *http.Client) *offeredModels {
	return &offeredModels{vendor: v, client: client, lists: map[string]offeredList{}, named: map[string]vendors.Model{}}
}

// forKey returns the models offered to key, the vendor's default first
// when its list names it.
func (o *offeredModels) forKey(ctx context.Context, key string) []vendors.Model {
	catalog := o.vendor.AnthropicModels()
	if o.vendor.Anthropic.List == nil || key == "" {
		return catalog
	}
	digest := sha256.Sum256([]byte(key))
	id := hex.EncodeToString(digest[:])
	o.mu.Lock()
	cached, ok := o.lists[id]
	o.mu.Unlock()
	if ok && time.Now().Before(cached.until) {
		return orFallback(cached.models, catalog)
	}
	listed, err := o.vendor.Anthropic.List(ctx, o.client, key)
	if err != nil {
		// A read the caller gave up on says nothing about the vendor.
		if ctx.Err() == nil {
			log.Printf("withclaude: %s model list: %v", o.vendor.ID, err)
			o.store(id, offeredList{until: time.Now().Add(offeredModelsRetry)})
		}
		return catalog
	}
	listed = defaultFirst(listed, catalog[0].ID)
	o.store(id, offeredList{models: listed, until: time.Now().Add(offeredModelsTTL)})
	return listed
}

// model returns the model a run asking for requested uses: that one when
// the catalog or any key's list offers it, otherwise the catalog's first.
func (o *offeredModels) model(requested string) vendors.Model {
	o.mu.Lock()
	named, ok := o.named[requested]
	o.mu.Unlock()
	if ok {
		return named
	}
	return vendors.Pick(o.vendor.AnthropicModels(), requested)
}

// store keeps list as the models offered to the key with digest id, and
// remembers each of them by ID.
func (o *offeredModels) store(id string, list offeredList) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.lists[id] = list
	for _, model := range list.models {
		o.named[model.ID] = model
	}
}

// defaultFirst returns models with the one whose ID is id first, when
// they include it, and otherwise unchanged.
func defaultFirst(models []vendors.Model, id string) []vendors.Model {
	index := slices.IndexFunc(models, func(model vendors.Model) bool { return model.ID == id })
	if index <= 0 {
		return models
	}
	ordered := append([]vendors.Model{models[index]}, models[:index]...)
	return append(ordered, models[index+1:]...)
}

// orFallback returns models, or fallback when models is empty.
func orFallback(models, fallback []vendors.Model) []vendors.Model {
	if len(models) == 0 {
		return fallback
	}
	return models
}
