package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"maps"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// grants are the gateway addresses in use, and the requests being made with
// them. They live in memory only, so a restart ends those of agent runs. One
// with a signed token opens again with its next request.
type grants struct {
	now func() time.Time

	mu     sync.Mutex
	active map[string]*grant
	calls  map[*grantedCall]struct{}
}

// grant is what one holder of an address may use: the protected secrets of a
// project. A run's grant is for the user it works for. One without a user is
// for the project's container: its setup, or its lasting address.
type grant struct {
	projectID vault.ProjectID
	email     string
	lasting   bool
	expires   time.Time
	// ended keeps a signed token from opening again.
	ended      bool
	used       map[string]bool
	refusals   int
	changes    int
	maxChanges int
}

// grantedCall is one request in progress. It ends with its answer, or as
// soon as the run, or the secret it uses, does.
type grantedCall struct {
	token     string
	projectID vault.ProjectID
	email     string
	lasting   bool
	key       string
	cancel    context.CancelFunc
}

// grantedBody ends its call when the answer has been read.
type grantedBody struct {
	io.ReadCloser
	end func()
}

// issue returns a new grant and drops the expired ones.
func (g *grants) issue(projectID vault.ProjectID, email string) (string, error) {
	raw := make([]byte, vault.GrantBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dropExpired()
	g.active[token] = &grant{
		projectID: projectID, email: email, expires: g.now().Add(vault.GrantTTL),
		used: map[string]bool{}, maxChanges: vault.MaxChangesPerRun,
	}
	return token, nil
}

// open makes the grant of a signed token active, unless it is or has ended.
// It must never be called with an unchecked token.
func (g *grants) open(token string, signed signedToken) {
	g.mu.Lock()
	defer g.mu.Unlock()
	issued := g.active[token]
	if signed.expires.IsZero() {
		// The counters of a lasting address start over once a day. A request
		// that began before may finish.
		if issued == nil || issued.expires.Sub(g.now()) <= vault.GrantTTL {
			g.active[token] = &grant{
				projectID: signed.projectID, lasting: true, expires: g.now().Add(vault.ProjectWindow + vault.GrantTTL),
				used: map[string]bool{}, maxChanges: vault.MaxChangesPerDay,
			}
		}
		return
	}
	if issued == nil && signed.expires.After(g.now()) {
		g.active[token] = &grant{
			projectID: signed.projectID, expires: signed.expires,
			used: map[string]bool{}, maxChanges: vault.MaxChangesPerRun,
		}
	}
}

// begin registers a request that uses key and returns the context it must
// run in, or nil when the grant is not active. Every call must be ended.
func (g *grants) begin(ctx context.Context, token, key string) (context.Context, *grantedCall) {
	g.mu.Lock()
	defer g.mu.Unlock()
	issued := g.usable(token)
	if issued == nil || !issued.expires.After(g.now()) {
		return ctx, nil
	}
	ctx, cancel := context.WithTimeout(ctx, min(issued.expires.Sub(g.now()), vault.GrantTTL))
	call := &grantedCall{
		token: token, projectID: issued.projectID, email: issued.email, lasting: issued.lasting, key: key, cancel: cancel,
	}
	g.calls[call] = struct{}{}
	return ctx, call
}

// end releases a request that is over.
func (g *grants) end(call *grantedCall) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.calls, call)
	call.cancel()
}

// firstRead reports whether the grant had not been used to read with key
// before, and remembers that it now has.
func (g *grants) firstRead(token, key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	issued := g.usable(token)
	if issued == nil || issued.used[key] {
		return false
	}
	issued.used[key] = true
	return true
}

// countChange counts a request that may change something and reports whether
// the grant allows another one.
func (g *grants) countChange(token string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	issued := g.usable(token)
	if issued == nil || issued.changes >= issued.maxChanges {
		return false
	}
	issued.changes++
	return true
}

// countRefusal counts a refused request and reports whether to record it.
func (g *grants) countRefusal(token string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	issued := g.usable(token)
	if issued == nil || issued.refusals >= vault.MaxRefusalsRecorded {
		return false
	}
	issued.refusals++
	return true
}

// revoke ends a grant and the requests made with it.
func (g *grants) revoke(token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.dropExpired()
	g.active[token] = &grant{ended: true, expires: g.now().Add(vault.GrantTTL)}
	for call := range g.calls {
		if call.token == token {
			call.cancel()
		}
	}
}

// interrupt ends the requests that use a project's secret, or any of its
// secrets when key is empty.
func (g *grants) interrupt(projectID vault.ProjectID, key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for call := range g.calls {
		if call.projectID == projectID && (key == "" || call.key == key) {
			call.cancel()
		}
	}
}

// usable returns the grant of token unless it has ended, while the lock is
// held. A request may still count towards one that has just expired.
func (g *grants) usable(token string) *grant {
	if issued := g.active[token]; issued != nil && !issued.ended {
		return issued
	}
	return nil
}

// dropExpired forgets the grants whose time is over, while the lock is held.
func (g *grants) dropExpired() {
	maps.DeleteFunc(g.active, func(_ string, issued *grant) bool { return !issued.expires.After(g.now()) })
}

// Close closes the site's body and ends the call.
func (b *grantedBody) Close() error {
	// First, because closing waits for the request, which this cancels.
	b.end()
	return b.ReadCloser.Close()
}
