package auth

import (
	"context"
	"sync"
)

// credentialManager coordinates CLI users of one provider's logins. All
// state is guarded by the owning AccountService's mutex. A probe never
// waits for a chat. A chat can cancel while another operation owns a login.
type credentialManager struct {
	runs    map[string]int
	probes  map[string]bool
	changed chan struct{}
}

// notify wakes waiters to check their own account under the service lock.
func (m *credentialManager) notify() {
	if m.changed != nil {
		close(m.changed)
		m.changed = nil
	}
}

// reserve acquires a run before the caller reads any credentials. Different
// accounts never wait for each other. Independent logins can share a run slot.
func (m *credentialManager) reserve(ctx context.Context, mu *sync.Mutex, id string, exclusive bool) (func(), error) {
	mu.Lock()
	defer mu.Unlock()
	for m.probes[id] || (exclusive && m.runs[id] > 0) {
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
	if m.runs == nil {
		m.runs = make(map[string]int)
	}
	m.runs[id]++
	return sync.OnceFunc(func() {
		mu.Lock()
		defer mu.Unlock()
		m.runs[id]--
		if m.runs[id] == 0 {
			delete(m.runs, id)
			m.notify()
		}
	}), nil
}

// busy reports whether the account already has a run or probe.
func (m *credentialManager) busy(id string) bool { return m.runs[id] > 0 || m.probes[id] }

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
