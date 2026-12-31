// Package notifications sends notifications. See README.md.
package notifications

import (
	"app/internal/core/module"
	"app/internal/modules/notifications/service"
	"app/internal/modules/notifications/storage"
	"app/internal/modules/notifications/transport"
)

// Module is what the app starts.
func Module() module.Module {
	return module.Module{
		Name: "notifications",
		Start: func(app module.App) error {
			notifications, err := service.New(storage.File{Path: app.Config.Data("push.json")}, nil)
			if err != nil {
				return err
			}
			app.Schedule.DeliverWith(notifications)
			transport.Connect(app.Routes, notifications, app.Config.Name)
			return nil
		},
	}
}
