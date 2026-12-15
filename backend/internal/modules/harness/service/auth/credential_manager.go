package auth

import (
	"context"
	"sync"
)

// credentialManager coordinates CLI users of one provider's logins. All
// state is guarded by the owning AccountService's mutex. A probe never
// waits for a chat. A chat can cancel while another operation owns a login.
type credentialManager struct {
	runs    map[string]*accountRuns
	probes  map[string]bool
	changed chan struct{}
}

// accountRuns tracks the homes using a login. Only the owner can renew it.
// An empty home requires exclusive access to the whole saved account.
type accountRuns struct {
	count    int
	homes    map[string]bool
	renewing bool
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

// reserve returns whether this run must use an access-only login, and its
// release function. Other homes can use the same account during renewal.
func (m *credentialManager) reserve(ctx context.Context, mu *sync.Mutex, id string, exclusive bool, home string) (bool, func(), error) {
	mu.Lock()
	defer mu.Unlock()
	for m.probes[id] || (exclusive && m.runs[id].blocks(home)) {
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
			return false, nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return false, nil, err
	}
	if m.runs == nil {
		m.runs = make(map[string]*accountRuns)
	}
	runs := m.runs[id]
	if runs == nil {
		runs = &accountRuns{homes: make(map[string]bool)}
		m.runs[id] = runs
	}
	runs.count++
	accessOnly := exclusive && runs.renewing
	if exclusive {
		runs.homes[home] = true
		runs.renewing = true
	}
	return accessOnly, sync.OnceFunc(func() {
		mu.Lock()
		defer mu.Unlock()
		runs.count--
		if exclusive {
			delete(runs.homes, home)
			if !accessOnly {
				runs.renewing = false
			}
		}
		if runs.count == 0 {
			delete(m.runs, id)
		}
		m.notify()
	}), nil
}

// busy reports whether the account already has a run or probe.
func (m *credentialManager) busy(id string) bool { return m.runs[id] != nil || m.probes[id] }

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
