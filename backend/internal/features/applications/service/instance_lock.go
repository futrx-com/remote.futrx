package service

import "sync"

// instanceLockSet serializes lifecycle and lazy-backend work per installed
// copy without making an unrelated application wait. Entries are reference
// counted so instance IDs do not accumulate for the lifetime of the server
// after uninstall or ordinary one-off calls.
type instanceLockSet struct {
	mu      sync.Mutex
	entries map[string]*instanceLock
}

// instanceLock is one instance's lock and the number of holders and waiters
// that keep it in the set.
type instanceLock struct {
	mu   sync.RWMutex
	refs int
}

// lock blocks until the caller exclusively owns id and returns its release
// function. The zero value is ready for use.
func (s *instanceLockSet) lock(id string) func() {
	entry := s.retain(id)
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		s.release(id, entry)
	}
}

// tryLock lets project-container recovery skip an instance whose own lifecycle
// operation is already preparing that same container. Waiting there would
// deadlock: the owning operation may itself be waiting for the project start.
func (s *instanceLockSet) tryLock(id string) (func(), bool) {
	entry := s.retain(id)
	if !entry.mu.TryLock() {
		s.release(id, entry)
		return nil, false
	}
	return func() {
		entry.mu.Unlock()
		s.release(id, entry)
	}, true
}

// rlock lets backend calls and event notifications for one running instance
// overlap while still excluding lifecycle and reconfiguration work.
func (s *instanceLockSet) rlock(id string) func() {
	entry := s.retain(id)
	entry.mu.RLock()
	return func() {
		entry.mu.RUnlock()
		s.release(id, entry)
	}
}

// retain returns id's lock, creating it, and counts the caller as a holder.
func (s *instanceLockSet) retain(id string) *instanceLock {
	s.mu.Lock()
	if s.entries == nil {
		s.entries = make(map[string]*instanceLock)
	}
	entry := s.entries[id]
	if entry == nil {
		entry = &instanceLock{}
		s.entries[id] = entry
	}
	entry.refs++
	s.mu.Unlock()
	return entry
}

// release drops a holder of id's lock, forgetting the lock with its last.
func (s *instanceLockSet) release(id string, entry *instanceLock) {
	s.mu.Lock()
	entry.refs--
	if entry.refs == 0 && s.entries[id] == entry {
		delete(s.entries, id)
	}
	s.mu.Unlock()
}

// tryRLock fences reverse runtime callbacks against lifecycle changes without
// waiting behind a writer. The host may already hold a read lock while it
// waits for that callback, so a blocking nested RLock would deadlock.
func (s *instanceLockSet) tryRLock(id string) (func(), bool) {
	entry := s.retain(id)
	if !entry.mu.TryRLock() {
		s.release(id, entry)
		return nil, false
	}
	return func() { entry.mu.RUnlock(); s.release(id, entry) }, true
}
