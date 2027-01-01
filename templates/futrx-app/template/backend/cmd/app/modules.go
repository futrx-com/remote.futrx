package main

import (
	"app/internal/core/module"
	// futrx:imports
	"app/internal/modules/notifications"
)

// The parts of this app, in the order they start.
func modules() []module.Module {
	return []module.Module{
		notifications.Module(),
		// futrx:modules
	}
}
