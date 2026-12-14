package service

import (
	"sort"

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
// passed validation; none of the definitions is delegable.
func PermissionDefinitions(apps []Application) []coreaccess.Definition {
	definitions := make([]coreaccess.Definition, 0)
	for _, application := range apps {
		for _, permission := range application.Permissions {
			kind := coreaccess.ScopeProject
			if permission.Scope == applications.PermissionScopePlatform {
				kind = coreaccess.ScopePlatform
			}
			baseline := coreaccess.BaselinePolicy(permission.Baseline)
			if baseline == "" {
				baseline = coreaccess.BaselineNone
			}
			definitions = append(definitions, coreaccess.Definition{
				Key:         PermissionKey(application.ID, permission.Action),
				Description: permission.Description,
				Scopes:      []coreaccess.ScopeKind{kind},
				Baseline:    baseline,
			})
		}
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].Key < definitions[j].Key })
	return definitions
}
