package options

import (
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// PermissionDefinitions separates global launch policy from account access.
func PermissionDefinitions() []rbac.Definition {
	return []rbac.Definition{{Key: PermissionManage, Description: "View and change global harness run settings for all accounts.", Scopes: []rbac.ScopeKind{rbac.ScopePlatform}, Baseline: rbac.BaselineAdmin}}
}
