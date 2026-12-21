package service

import (
	"context"
	"log"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// blockEnforcer keeps blocked releases from running. Once started it enforces
// the saved block list at once, then refreshes and enforces it about every
// applications.BlockListInterval, whether or not anyone opens the marketplace.
type blockEnforcer struct {
	blocks    *blockList
	inventory *inventory
	installer Installer
	backends  *backendRunner
	events    *lifecycleEvents
	once      sync.Once
	cancel    context.CancelFunc
	done      chan struct{}
}

// start runs the checks until ctx ends or close is called. Only the first
// call starts them.
func (e *blockEnforcer) start(ctx context.Context) {
	e.once.Do(func() {
		ctx, cancel := context.WithCancel(ctx)
		e.cancel, e.done = cancel, make(chan struct{})
		go func() {
			defer close(e.done)
			e.enforce(ctx)
			failing := false
			for {
				err := e.refresh(ctx)
				if err != nil && !failing && ctx.Err() == nil {
					log.Printf("applications: refresh block list, keeping the last one: %v", err)
				}
				failing = err != nil
				select {
				case <-ctx.Done():
					return
				case <-time.After(applications.BlockListInterval + rand.N(applications.BlockListJitter)):
				}
			}
		}()
	})
}

// refresh reads the current block list and enforces it. A failed read
// enforces the last one. A server without marketplace packages has nothing to
// block and asks for nothing.
func (e *blockEnforcer) refresh(ctx context.Context) error {
	if !slices.ContainsFunc(e.inventory.registry.List(), fromMarketplace) {
		return nil
	}
	err := e.blocks.refresh(ctx)
	e.enforce(ctx)
	return err
}

// enforce stops every installed copy the block list halts.
func (e *blockEnforcer) enforce(ctx context.Context) {
	instances, err := e.inventory.store.ListAll(ctx)
	if err != nil {
		log.Printf("applications: list instances to block: %v", err)
		return
	}
	e.instances(ctx, instances)
}

// project enforces the list in one project whose container just started. The
// container brings its enabled services up by itself, including those that
// could not be stopped while it was down.
func (e *blockEnforcer) project(ctx context.Context, projectID string) {
	instances, err := e.inventory.store.ListProject(ctx, projectID)
	if err != nil {
		log.Printf("applications: list project %s instances to block: %v", projectID, err)
		return
	}
	e.instances(ctx, instances)
}

// instances stops those of the given copies the block list halts.
func (e *blockEnforcer) instances(ctx context.Context, instances []applications.Instance) {
	for _, snapshot := range instances {
		if ctx.Err() != nil {
			return
		}
		if application, ok := e.inventory.registry.Get(snapshot.ApplicationID); ok && e.blocks.halts(snapshot, application) {
			e.instance(ctx, snapshot.ID)
		}
	}
}

// instance stops one halted copy and keeps its data. A running copy is
// recorded as stopped, never as failed: retrying a failed copy would discard
// its data. The processes are stopped whatever the recorded status, because an
// earlier attempt may have failed or found the project container down.
func (e *blockEnforcer) instance(ctx context.Context, instanceID string) {
	unlock := e.inventory.locks.lock(instanceID)
	defer unlock()
	inst, application, err := e.inventory.load(ctx, instanceID)
	if err != nil || !e.blocks.halts(inst, application) {
		return
	}
	if inst.Status == applications.StatusRunning {
		log.Printf("applications: stopping %s (%s): %v", inst.Name, inst.ID, e.blocks.check(application))
		if err := e.inventory.saveStatus(ctx, &inst, applications.StatusStopped, ""); err != nil {
			log.Printf("applications: record blocked %s as stopped: %v", inst.ID, err)
		} else {
			e.events.transition(ctx, inst, applications.StatusRunning, applications.StatusStopped)
		}
	}
	if err := e.backends.stop(ctx, application, inst); err != nil {
		log.Printf("applications: stop backend of blocked %s: %v", inst.ID, err)
	}
	if e.installer == nil || inst.ContainerName == "" || !needsProvisioning(inst, application) {
		return
	}
	// This never wakes a project container that is down.
	if err := e.installer.Stop(ctx, InstallSpec{Application: application, Instance: inst}); err != nil {
		log.Printf("applications: stop blocked %s: %v", inst.ID, err)
	}
}

// close stops the checks, if they were started, and waits for them.
func (e *blockEnforcer) close() {
	if e.cancel != nil {
		e.cancel()
		<-e.done
	}
}
