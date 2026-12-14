package service

import (
	"sort"
	"strings"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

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
