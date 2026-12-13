package service

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// backgroundRestorer keeps the backends of running copies that ask for
// background execution alive: it restores them every
// applications.BackgroundRestoreInterval once started.
type backgroundRestorer struct {
	inventory *inventory
	backends  *backendRunner
	once      sync.Once
	cancel    context.CancelFunc
	done      chan struct{}
}

// start runs the restore loop until ctx ends or close is called. Only the
// first call starts it.
func (b *backgroundRestorer) start(ctx context.Context) {
	b.once.Do(func() {
		ctx, cancel := context.WithCancel(ctx)
		b.cancel, b.done = cancel, make(chan struct{})
		go func() {
			defer close(b.done)
			ticker := time.NewTicker(applications.BackgroundRestoreInterval)
			defer ticker.Stop()
			for {
				b.restore(ctx)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	})
}

// restore restores every running background backend once. Ordinary
// request-driven backends stay lazy.
func (b *backgroundRestorer) restore(ctx context.Context) {
	instances, err := b.inventory.store.ListAll(ctx)
	if err != nil {
		log.Printf("applications: background restore: %v", err)
		return
	}
	for _, i := range instances {
		if ctx.Err() != nil {
			return
		}
		_, app, err := b.inventory.load(ctx, i.ID)
		if err != nil || i.Status != applications.StatusRunning || app.Backend == nil || !app.Backend.Background {
			continue
		}
		if err := b.backends.restore(ctx, i.ID); err != nil {
			log.Printf("applications: restore background %s: %v", i.ID, err)
		}
	}
}

// close stops the restore loop, if it was started, and waits for it.
func (b *backgroundRestorer) close() {
	if b.cancel != nil {
		b.cancel()
		<-b.done
	}
}
