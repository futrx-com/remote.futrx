package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// applicationGrant is what one issued capability admits: the turn it was
// issued to and the installation it reaches of each application.
type applicationGrant struct {
	request   runservice.ApplicationToolRequest
	instances map[string]string
	expires   time.Time
}

// applicationTools issues agent turns capabilities to call application
// backends and forwards the calls made with them.
type applicationTools struct {
	mu        sync.Mutex
	apiURL    string
	grants    map[string]applicationGrant
	now       func() time.Time
	inventory *inventory
	runtime   *agentRuntime
	backends  *backendRunner
	// permissions gates installations that declare project-use or platform-use.
	permissions *permissionGate
}

// newApplicationTools returns tools whose agent API is served under baseURL.
func newApplicationTools(baseURL string, inv *inventory, runtime *agentRuntime, backends *backendRunner, permissions *permissionGate) *applicationTools {
	return &applicationTools{
		apiURL: strings.TrimRight(baseURL, "/") + applications.AgentAPIPath, grants: map[string]applicationGrant{}, now: time.Now,
		inventory: inv, runtime: runtime, backends: backends, permissions: permissions,
	}
}

// issue grants a turn access only to running, explicitly opted-in
// installations visible to that chat. A background application's tools are
// limited to its own installation; workflow permissions stay in it.
func (t *applicationTools) issue(ctx context.Context, request runservice.ApplicationToolRequest) (runservice.ApplicationToolAccess, error) {
	if t.runtime == nil {
		return runservice.ApplicationToolAccess{}, nil
	}
	if request.Actor.Email == "" {
		return runservice.ApplicationToolAccess{}, nil
	}
	instances, err := t.inventory.store.ListAll(ctx)
	if err != nil {
		return runservice.ApplicationToolAccess{}, err
	}
	candidates := []applications.Instance{}
	for _, i := range instances {
		if i.Status != applications.StatusRunning || (i.Scope == applications.ScopeProject && i.ProjectID != string(request.ProjectID)) || (request.ApplicationInstanceID != "" && i.ID != request.ApplicationInstanceID) {
			continue
		}
		_, app, err := t.inventory.load(ctx, i.ID)
		if err == nil && app.Backend != nil && app.Backend.AgentTools {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return runservice.ApplicationToolAccess{}, nil
	}
	actor, err := t.runtime.authorize(ctx, applications.Instance{ID: request.ApplicationInstanceID, Scope: applications.ScopeProject, ProjectID: string(request.ProjectID)}, string(request.ChatID), strings.ToLower(strings.TrimSpace(request.Actor.Email)))
	if err != nil {
		return runservice.ApplicationToolAccess{}, err
	}
	request.Actor = actor
	request.Context = append([]byte(nil), request.Context...)
	grant := applicationGrant{request: request, instances: map[string]string{}, expires: t.now().Add(4 * time.Hour)}
	access := runservice.ApplicationToolAccess{}
	for _, i := range candidates {
		if i.Status != applications.StatusRunning || (i.Scope == applications.ScopeProject && i.ProjectID != string(request.ProjectID)) {
			continue
		}
		if request.ApplicationInstanceID != "" && i.ID != request.ApplicationInstanceID {
			continue
		}
		_, app, err := t.inventory.load(ctx, i.ID)
		if err != nil || app.Backend == nil || !app.Backend.AgentTools {
			continue
		}
		if app.Backend.Audience() == applications.BackendAccessAdmin && !actor.IsAdmin {
			continue
		}
		if !t.permissions.allowed(actingAs(ctx, actor.Email), app, i) {
			continue
		}
		if existing, ok := grant.instances[app.ID]; ok {
			prior, _, err := t.inventory.load(ctx, existing)
			if err == nil && prior.Scope == applications.ScopeProject {
				continue
			}
		}
		grant.instances[app.ID] = i.ID

	}
	if len(grant.instances) == 0 {
		return access, nil
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return access, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	tools := t
	tools.mu.Lock()
	for key, g := range tools.grants {
		if !g.expires.After(tools.now()) {
			delete(tools.grants, key)
		}
	}
	tools.grants[token] = grant
	tools.mu.Unlock()
	access.Env = map[string]string{"REMOTE_APPLICATION_API": tools.apiURL, "REMOTE_APPLICATION_GRANT": token}
	access.Revoke = func() { tools.mu.Lock(); delete(tools.grants, token); tools.mu.Unlock() }
	return access, nil
}

// call forwards an agent tool call to the backend the grant named token
// admits for applicationID.
func (t *applicationTools) call(ctx context.Context, token, applicationID string, request api.Request) (api.Response, error) {
	if t.runtime == nil {
		return api.Response{}, applications.ErrInvalidAgentGrant
	}
	tools := t
	tools.mu.Lock()
	grant, ok := tools.grants[token]
	if ok && !grant.expires.After(tools.now()) {
		delete(tools.grants, token)
		ok = false
	}
	tools.mu.Unlock()
	if !ok {
		return api.Response{}, applications.ErrInvalidAgentGrant
	}
	id, ok := grant.instances[applicationID]
	if !ok {
		return api.Response{}, api.ErrAgentAccess
	}
	instance, app, err := t.inventory.load(ctx, id)
	if err != nil || instance.Status != applications.StatusRunning || app.Backend == nil || !app.Backend.AgentTools {
		return api.Response{}, api.ErrAgentAccess
	}
	actor, err := t.runtime.authorize(ctx, instance, string(grant.request.ChatID), grant.request.Actor.Email)
	if err != nil {
		return api.Response{}, err
	}
	request.Agent = &api.AgentContext{ChatID: string(grant.request.ChatID)}
	if id == grant.request.ApplicationInstanceID {
		request.Agent.Background = true
		request.Agent.RequestID = grant.request.ApplicationRequestID
		request.Agent.Context = append([]byte(nil), grant.request.Context...)
	}
	// The grant authenticated the turn's user; decide on their behalf.
	response, err := t.backends.call(withSurface(actingAs(ctx, actor.Email), "agent-tool"), id, request, api.Caller{Email: actor.Email, IsAdmin: actor.IsAdmin})
	if errors.Is(err, applications.ErrAccessDenied) || errors.Is(err, applications.ErrAccessUnauthenticated) {
		return api.Response{}, api.ErrAgentAccess
	}
	return response, err
}

// actingAs carries the user an agent grant was issued to, already
// authenticated and checked by agentRuntime.authorize, so permission checks
// decide for them rather than for the anonymous agent API request.
func actingAs(ctx context.Context, email string) context.Context {
	return coreaccess.ContextWithActor(ctx, coreaccess.UserActor(email))
}
