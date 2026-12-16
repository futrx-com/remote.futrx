package options

import rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"

const PermissionManage rbac.Key = "agents.options.manage"

const (
	// LevelUser holds a user's own defaults, the widest level.
	LevelUser Level = "user"
	// LevelProject holds a project's values, over the user's.
	LevelProject Level = "project"
	// LevelChat holds one chat's values, the narrowest level.
	LevelChat Level = "chat"
)
