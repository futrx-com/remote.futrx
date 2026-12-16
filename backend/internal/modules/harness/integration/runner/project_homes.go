package runner

import (
	"bytes"
	"context"
	"sync"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// projectHomes tracks the live homes for one harness.
type projectHomes struct {
	mu     sync.Mutex
	active map[string]*projectHome
}

// projectHome spans preparation, execution, and any background work.
// The gate guards initial provisioning and credential transfers.
type projectHome struct {
	servers processGroup
	refs    int
	gate    chan struct{}
	home    *accountHome
	login   auth.RunCredential
}

// acquire keeps the destination alive until the final run releases it.
func (m *projectHomes) acquire(scope string) (*projectHome, func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		m.active = make(map[string]*projectHome)
	}
	h := m.active[scope]
	if h == nil {
		h = &projectHome{gate: make(chan struct{}, 1)}
		m.active[scope] = h
	}
	h.refs++
	return h, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		h.refs--
		if h.refs == 0 {
			delete(m.active, scope)
		}
	}
}

// lock waits for any active credential writer.
func (h *projectHome) lock(ctx context.Context) error {
	select {
	case h.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// unlock lets the next writer proceed.
func (h *projectHome) unlock() { <-h.gate }

// prepare installs credentials once, then lets other runs prepare independently.
func (h *projectHome) prepare(ctx context.Context, p *provider, t *turn) error {
	if h == nil {
		return p.prepare(ctx, t)
	}
	if err := h.lock(ctx); err != nil {
		return err
	}
	if h.home != nil {
		// Start each watcher from the installed value, including when an
		// exchange completed while this turn was waiting for the first seed.
		t.home = h.home
		*t.grant.account = h.login
		h.unlock()
		return p.prepare(ctx, t)
	}
	defer h.unlock()
	if err := p.prepare(ctx, t); err != nil {
		return err
	}
	h.home = t.home
	h.login = *t.grant.account
	return nil
}

// publishAccess rechecks the latest credential under the gate. Multiple
// watchers may observe a rotation in a different order. A late callback
// cannot restore an older login or duplicate a successful transfer.
func (h *projectHome) publishAccess(ctx context.Context, p *provider, t *turn) error {
	if err := h.lock(ctx); err != nil {
		return err
	}
	defer h.unlock()
	next, err := p.store.accounts.CurrentAccess(ctx, h.login.AccountID)
	if err != nil {
		return err
	}
	if bytes.Equal(h.login.Credential, next.Credential) {
		return nil
	}
	if err := p.updateAccess(ctx, t, h.login, next); err != nil {
		return err
	}
	h.login = next
	return nil
}

// sessionScope identifies a native writer. A fork reads a checkpoint and
// writes its own thread. A resume excludes other writers to that native
// session, even via aliases.
func sessionScope(req service.RunRequest) string {
	writer := "chat:" + req.ConversationID
	if req.ResumeID != "" && !req.Fork {
		writer = "session:" + req.ResumeID
	}
	return harnessruntime.AccountHomeScope("", req.ProjectID, writer)
}
