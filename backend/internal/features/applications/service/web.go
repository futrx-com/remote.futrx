package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// webTargets resolves the running project installations that serve a web
// origin, a relayed socket, or the Browser viewer. Caller and project
// authorization belong to the caller of these lookups.
type webTargets struct {
	registry Registry
	store    Store
}

// WebTarget contains only the routing identity of a running project web app.
// Caller/project authorization belongs to the transport; secrets never leave here.
type WebTarget struct {
	Subdomain  string
	InstanceID string
	ProjectID  string
	Port       int
}

// SocketTarget is the routing identity of a running project application whose
// service accepts relayed browser WebSockets.
type SocketTarget struct {
	InstanceID string
	ProjectID  string
	Port       int
}

// webSubdomainLabel is one DNS label of up to 63 lowercase letters, digits,
// and inner hyphens.
var webSubdomainLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// project returns the running web installation of applicationID in
// projectID.
func (w *webTargets) project(ctx context.Context, projectID, applicationID string) (WebTarget, bool, error) {
	instances, err := w.store.ListProject(ctx, projectID)
	if err != nil {
		return WebTarget{}, false, err
	}
	for _, instance := range instances {
		if instance.ApplicationID == applicationID && instance.ProjectID == projectID {
			if target, ok := w.of(instance); ok {
				return target, true, nil
			}
		}
	}
	return WebTarget{}, false, nil
}

// instance returns the web routing identity of one running installation.
func (w *webTargets) instance(ctx context.Context, instanceID string) (WebTarget, bool, error) {
	instance, ok, err := w.store.Get(ctx, instanceID)
	if err != nil || !ok {
		return WebTarget{}, false, err
	}
	target, ok := w.of(instance)
	return target, ok, nil
}

// of returns the web target of a running project installation whose
// application declares a web service.
func (w *webTargets) of(instance applications.Instance) (WebTarget, bool) {
	application, ok := w.registry.Get(instance.ApplicationID)
	if !ok || application.Web == nil || instance.Scope != applications.ScopeProject ||
		instance.ProjectID == "" || instance.Status != applications.StatusRunning {
		return WebTarget{}, false
	}
	return WebTarget{Subdomain: application.Web.Subdomain, InstanceID: instance.ID, ProjectID: instance.ProjectID, Port: application.Web.Port}, true
}

// bySubdomain resolves a label only inside the selected project.
// Ambiguous labels fail closed instead of choosing an arbitrary installation.
func (w *webTargets) bySubdomain(ctx context.Context, projectID, label string) (WebTarget, bool, error) {
	instances, err := w.store.ListProject(ctx, projectID)
	if err != nil {
		return WebTarget{}, false, err
	}
	var result WebTarget
	found := false
	for _, instance := range instances {
		target, ok := w.of(instance)
		if ok && target.ProjectID == projectID && target.Subdomain == label {
			if found {
				return WebTarget{}, false, nil
			}
			result, found = target, true
		}
	}
	return result, found, nil
}

// socket resolves a project installation that declares a socket and is
// running.
func (w *webTargets) socket(ctx context.Context, instanceID string) (SocketTarget, bool, error) {
	instance, ok, err := w.store.Get(ctx, instanceID)
	if err != nil || !ok {
		return SocketTarget{}, false, err
	}
	application, ok := w.registry.Get(instance.ApplicationID)
	if !ok || application.Socket == nil || instance.Scope != applications.ScopeProject ||
		instance.ProjectID == "" || instance.Status != applications.StatusRunning {
		return SocketTarget{}, false, nil
	}
	return SocketTarget{InstanceID: instance.ID, ProjectID: instance.ProjectID, Port: application.Socket.Port}, true, nil
}

// browserViewer returns the viewer id of email's device in the project's
// running Browser installation, or "" without one.
func (w *webTargets) browserViewer(ctx context.Context, projectID, email, device string) (string, error) {
	instances, err := w.store.ListProject(ctx, projectID)
	if err != nil {
		return "", err
	}
	for _, instance := range instances {
		if instance.ApplicationID == "browser" && instance.ProjectID == projectID &&
			instance.Scope == applications.ScopeProject && instance.Status == applications.StatusRunning {
			return api.BrowserViewerID(instance.Env[api.BrowserAccessTokenKey], email, device), nil
		}
	}
	return "", nil
}

// ValidWebSubdomain requires one DNS label without the reserved -- separator.
func ValidWebSubdomain(label string) bool {
	return webSubdomainLabel.MatchString(label) && !strings.Contains(label, "--")
}
