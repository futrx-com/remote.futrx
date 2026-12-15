package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"time"
)

// credentialManager coordinates CLI users of one provider's logins. All
// state is guarded by the owning AccountService's mutex. A probe never
// waits for a chat. A chat can cancel while another operation owns a login.
type credentialManager struct {
	runs     map[string]*accountRuns
	renewals map[string]*loginRenewal
	pending  map[string]json.RawMessage
	probes   map[string]bool
	changed  chan struct{}
}

// loginRenewal is one private host operation shared across all homes of
// this account. The outcome stays private until persistence succeeds.
type loginRenewal struct {
	done      chan struct{}
	source    json.RawMessage
	candidate json.RawMessage
	err       error
}

// accountRuns tracks the homes using a login and wakes them on rotation.
// An empty home requires exclusive access to the whole saved account.
type accountRuns struct {
	count   int
	homes   map[string]bool
	updated chan struct{}
	retryAt time.Time
}

// renewal returns the exchange already in flight, or starts a new one.
// A pending candidate was exchanged successfully but has yet to be saved.
func (m *credentialManager) renewal(id string, source json.RawMessage) (*loginRenewal, bool) {
	if work := m.renewals[id]; work != nil {
		return work, false
	}
	if m.renewals == nil {
		m.renewals = make(map[string]*loginRenewal)
	}
	work := &loginRenewal{done: make(chan struct{}), source: source, candidate: m.pending[id]}
	m.renewals[id] = work
	return work, true
}

// committed discards superseded pending writes and wakes only the homes
// whose credentials changed, including on reconnect or account removal.
func (m *credentialManager) committed(prev, next AccountSet) {
	changed := func(id string) bool {
		old, _ := prev.Find(id)
		updated, _ := next.Find(id)
		return !bytes.Equal(old.Credential, updated.Credential)
	}
	for id := range m.pending {
		if changed(id) {
			delete(m.pending, id)
		}
	}
	for id, runs := range m.runs {
		if changed(id) {
			runs.retryAt = time.Time{}
			close(runs.updated)
			runs.updated = make(chan struct{})
		}
	}
}

// blocks prevents two CLIs from writing the same home, including native forks.
func (r *accountRuns) blocks(home string) bool {
	return r != nil && (home == "" || r.homes[""] || r.homes[home])
}

// notify wakes waiters to check their own account under the service lock.
func (m *credentialManager) notify() {
	if m.changed != nil {
		close(m.changed)
		m.changed = nil
	}
}

// reserve serializes writes to a home. A host renewal can outlive the
// last cancelled chat, so unscoped operations must wait for it as well.
func (m *credentialManager) reserve(ctx context.Context, mu *sync.Mutex, id string, exclusive bool, home string) (func(), error) {
	mu.Lock()
	defer mu.Unlock()
	for m.probes[id] || (exclusive && m.runs[id].blocks(home)) || (home == "" && m.renewals[id] != nil) {
		if m.changed == nil {
			m.changed = make(chan struct{})
		}
		changed := m.changed
		mu.Unlock()
		select {
		case <-ctx.Done():
		case <-changed:
		}
		mu.Lock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if home == "" && m.pending[id] != nil {
		return nil, ErrRenewalRequired
	}
	if m.runs == nil {
		m.runs = make(map[string]*accountRuns)
	}
	runs := m.runs[id]
	if runs == nil {
		runs = &accountRuns{homes: make(map[string]bool), updated: make(chan struct{})}
		m.runs[id] = runs
	}
	runs.count++
	if exclusive {
		runs.homes[home] = true
	}
	return sync.OnceFunc(func() {
		mu.Lock()
		defer mu.Unlock()
		runs.count--
		if exclusive {
			delete(runs.homes, home)
		}
		if runs.count == 0 {
			delete(m.runs, id)
		}
		m.notify()
	}), nil
}

// busy reports whether the account already has a run or probe.
func (m *credentialManager) busy(id string) bool {
	return m.runs[id] != nil || m.probes[id] || m.renewals[id] != nil || m.pending[id] != nil
}

// probe reserves an idle account while a short operation can rotate its login.
// The caller holds mu on entry and must release it before calling the result.
func (m *credentialManager) probe(mu *sync.Mutex, id string) func() {
	if m.probes == nil {
		m.probes = make(map[string]bool)
	}
	m.probes[id] = true
	return func() {
		mu.Lock()
		defer mu.Unlock()
		delete(m.probes, id)
		m.notify()
	}
}
