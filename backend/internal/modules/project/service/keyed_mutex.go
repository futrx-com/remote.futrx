package service

import (
	"context"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// keyedMutex hands out one mutex per key, created on first use. A caller holds
// a key's lock exclusively; different keys never block each other.
type keyedMutex struct {
	mu    sync.Mutex
	locks map[project.ID]chan struct{}
}

// lock blocks until the caller owns key's mutex and returns its unlock func.
func (k *keyedMutex) lock(key project.ID) func() {
	unlock, _ := k.lockContext(context.Background(), key)
	return unlock
}

// lockContext lets a canceled waiter leave the queue without starting work
// when an earlier project transition eventually finishes.
func (k *keyedMutex) lockContext(ctx context.Context, key project.ID) (func(), error) {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = make(map[project.ID]chan struct{})
	}
	slot := k.locks[key]
	if slot == nil {
		slot = make(chan struct{}, 1)
		k.locks[key] = slot
	}
	k.mu.Unlock()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
