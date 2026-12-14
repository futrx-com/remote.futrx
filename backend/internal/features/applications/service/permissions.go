package service

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// ApplicationPermissionRegistry accepts the permission definitions installed
// applications declare, replacing the whole set at once. The access service
// implements it.
type ApplicationPermissionRegistry interface {
	ReplaceApplicationDefinitions(definitions []coreaccess.Definition) error
}

// permissionSync keeps the registry's application definitions equal to what
// the catalog declares. A nil *permissionSync registers nothing.
type permissionSync struct {
	registry ApplicationPermissionRegistry
	catalog  Registry
	audit    coreaudit.Recorder

	// mu makes "list the catalog, map, replace" one step, so two concurrent
	// catalog changes cannot leave the older listing registered.
	// packageManager.writes already serializes package changes and is the
	// primary guarantee; this mutex is defence in depth for any other caller.
	mu sync.Mutex
	// keys is the set of keys last registered, per application id.
	keys map[string][]string
}

// PermissionKey is the registry key of an application's action:
// app.<application id>.<action>.
func PermissionKey(appID, action string) coreaccess.Key {
	return coreaccess.Key(applications.PermissionKeyPrefix + "." + appID + "." + action)
}

// PermissionDefinitions maps every declared application permission one-to-one
// to a registry definition, sorted by key. Applications are expected to have
// passed catalog validation: an entry with an unknown scope is skipped rather
// than defaulted. None of the definitions is delegable.
func PermissionDefinitions(apps []Application) []coreaccess.Definition {
	definitions := make([]coreaccess.Definition, 0)
	for _, application := range apps {
		for _, permission := range application.Permissions {
			var kind coreaccess.ScopeKind
			switch permission.Scope {
			case applications.PermissionScopeProject:
				kind = coreaccess.ScopeProject
			case applications.PermissionScopePlatform:
				kind = coreaccess.ScopePlatform
			default:
				continue
			}
			baseline := coreaccess.BaselinePolicy(permission.Baseline)
			if baseline == "" {
				baseline = coreaccess.BaselineNone
			}
			definitions = append(definitions, coreaccess.Definition{
				Key:         PermissionKey(application.ID, permission.Action),
				Description: strings.TrimSpace(permission.Description),
				Scopes:      []coreaccess.ScopeKind{kind},
				Baseline:    baseline,
			})
		}
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].Key < definitions[j].Key })
	return definitions
}

// newPermissionSync returns nil when there is no registry to keep current.
func newPermissionSync(registry ApplicationPermissionRegistry, catalog Registry, audit coreaudit.Recorder) *permissionSync {
	if registry == nil || catalog == nil {
		return nil
	}
	return &permissionSync{
		registry: registry,
		catalog:  catalog,
		audit:    coreaudit.RecorderOrNop(audit),
		keys:     keysByApplication(PermissionDefinitions(catalog.List())),
	}
}

// sync registers the catalog's permissions after the catalog changed because
// of applicationID. A failure is logged and audited and never undoes the
// package change that triggered it.
func (p *permissionSync) sync(ctx context.Context, applicationID string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	definitions := PermissionDefinitions(p.catalog.List())
	target := coreaudit.Target{Type: coreaudit.TargetApplication, ID: applicationID}
	if err := p.registry.ReplaceApplicationDefinitions(definitions); err != nil {
		log.Printf("applications: register permissions after changing %s: %v", applicationID, err)
		p.audit.Record(ctx, coreaudit.Result(coreaudit.ActionApplicationPermissionsReplaced, target,
			coreaudit.Meta{"applicationId": applicationID}, err))
		return
	}
	next := keysByApplication(definitions)
	for id := range unionKeys(p.keys, next) {
		added, removed := keyDifference(p.keys[id], next[id])
		if added == 0 && removed == 0 {
			continue
		}
		p.audit.Record(ctx, coreaudit.Success(coreaudit.ActionApplicationPermissionsReplaced,
			coreaudit.Target{Type: coreaudit.TargetApplication, ID: id},
			coreaudit.Meta{"applicationId": id, "added": added, "removed": removed, "keys": len(next[id])}))
	}
	p.keys = next
}

// keysByApplication groups definition keys by the application that owns them.
func keysByApplication(definitions []coreaccess.Definition) map[string][]string {
	grouped := make(map[string][]string)
	prefix := applications.PermissionKeyPrefix + "."
	for _, definition := range definitions {
		rest := strings.TrimPrefix(string(definition.Key), prefix)
		id, _, _ := strings.Cut(rest, ".")
		grouped[id] = append(grouped[id], string(definition.Key))
	}
	return grouped
}

// unionKeys returns every application id in either map.
func unionKeys(a, b map[string][]string) map[string]struct{} {
	ids := make(map[string]struct{}, len(a)+len(b))
	for id := range a {
		ids[id] = struct{}{}
	}
	for id := range b {
		ids[id] = struct{}{}
	}
	return ids
}

// keyDifference counts the keys only in next (added) and only in previous
// (removed).
func keyDifference(previous, next []string) (added, removed int) {
	was := make(map[string]bool, len(previous))
	for _, key := range previous {
		was[key] = true
	}
	for _, key := range next {
		if was[key] {
			delete(was, key)
		} else {
			added++
		}
	}
	return added, len(was)
}
