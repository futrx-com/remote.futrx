package service

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// calls are the requests being made with protected secrets, and what each
// project has used today. They live in memory only.
type calls struct {
	now func() time.Time

	mu     sync.Mutex
	active map[*call]struct{}
	days   map[vault.ProjectID]*day
}

// call is one request in progress. It ends with its answer, or as soon as a
// secret it uses does.
type call struct {
	token     string
	projectID vault.ProjectID
	key       string // of the secret whose address was called
	cancel    context.CancelFunc
	// used are the secrets whose placeholders the request has.
	used usedSecrets
	// sent means the site may have got the request.
	sent bool
}

// day counts what a project did until its counters start over.
type day struct {
	ends     time.Time
	read     map[string]bool
	refusals int
	changes  int
}

// callBody ends its call when the answer has been read.
type callBody struct {
	io.ReadCloser
	end func()
}

// begin registers a request that uses a project's secret key and returns the
// context it must run in. Every call must be ended.
func (c *calls) begin(ctx context.Context, token string, id vault.ProjectID, key string) (context.Context, *call) {
	ctx, cancel := context.WithTimeout(ctx, vault.RequestTTL)
	started := &call{token: token, projectID: id, key: key, cancel: cancel}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.active[started] = struct{}{}
	return ctx, started
}

// end releases a request that is over.
func (c *calls) end(ended *call) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.active, ended)
	ended.cancel()
}

// firstRead reports whether the project had not read with one of keys today,
// and remembers that it now has.
func (c *calls) firstRead(id vault.ProjectID, keys []string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	today, first := c.today(id), false
	for _, key := range keys {
		first = first || !today.read[key]
		today.read[key] = true
	}
	return first
}

// countChange counts a request that may change something and reports whether
// the project may make another one today.
func (c *calls) countChange(id vault.ProjectID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	today := c.today(id)
	if today.changes >= vault.MaxChangesPerDay {
		return false
	}
	today.changes++
	return true
}

// countRefusal counts a refused request and reports whether to record it.
func (c *calls) countRefusal(id vault.ProjectID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	today := c.today(id)
	if today.refusals >= vault.MaxRefusalsPerDay {
		return false
	}
	today.refusals++
	return true
}

// interrupt ends the requests that use a project's secret, and has those that
// have not got to its placeholder yet refuse it.
func (c *calls) interrupt(id vault.ProjectID, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for started := range c.active {
		if started.projectID == id && (started.used.revoke(key) || started.key == key) {
			started.cancel()
		}
	}
}

// forget ends every request of a deleted project and drops its counters.
func (c *calls) forget(id vault.ProjectID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for started := range c.active {
		if started.projectID == id {
			started.cancel()
		}
	}
	delete(c.days, id)
}

// today returns the project's current counters, while the lock is held.
func (c *calls) today(id vault.ProjectID) *day {
	today := c.days[id]
	if today == nil || !today.ends.After(c.now()) {
		today = &day{ends: c.now().Add(vault.CounterWindow), read: map[string]bool{}}
		c.days[id] = today
	}
	return today
}

// Close closes the site's body and ends the call.
func (b *callBody) Close() error {
	// First, because closing waits for the request, which this cancels.
	b.end()
	return b.ReadCloser.Close()
}
