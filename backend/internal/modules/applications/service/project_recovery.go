package service

import (
	"context"
	"log"
	"sync"
)

// projectRecovery owns the online recovery workers. The server may discover
// many running projects at once, so limit concurrent container checks.
type projectRecovery struct {
	mu       sync.Mutex
	active   map[string]*recoveryJob
	slots    chan struct{}
	closed   bool
	restores *restorer
}

// recoveryJob belongs to one running container. A replacement must drain the
// old job before touching that container's filesystem.
type recoveryJob struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// schedule coalesces duplicate readiness notifications for this container.
// Project lifecycle transitions are serialized by the project service.
func (r *projectRecovery) schedule(ctx context.Context, id string, replaced bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.active[id] != nil || ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	job := &recoveryJob{cancel: cancel, done: make(chan struct{})}
	r.active[id] = job
	go func() {
		defer func() {
			cancel()
			r.mu.Lock()
			delete(r.active, id)
			close(job.done)
			r.mu.Unlock()
		}()
		select {
		case r.slots <- struct{}{}:
			defer func() { <-r.slots }()
		case <-ctx.Done():
			return
		}
		if err := r.restores.project(ctx, id, replaced); err != nil && ctx.Err() == nil {
			log.Printf("applications: recover project %s: %v", id, err)
		}
	}()
}

// stop cancels work for a container before a stop, restart or deletion.
func (r *projectRecovery) stop(id string) {
	r.mu.Lock()
	job := r.active[id]
	r.mu.Unlock()
	if job != nil {
		job.cancel()
		<-job.done
	}
}

// close stops accepting work and drains workers before backend shutdown.
func (r *projectRecovery) close() {
	r.mu.Lock()
	r.closed = true
	var jobs []*recoveryJob
	for _, job := range r.active {
		job.cancel()
		jobs = append(jobs, job)
	}
	r.mu.Unlock()
	for _, job := range jobs {
		<-job.done
	}
}
