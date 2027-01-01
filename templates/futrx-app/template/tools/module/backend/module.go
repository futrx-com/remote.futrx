// Package zzitems keeps the user's zz items. See README.md.
package zzitems

import (
	"app/internal/core/module"
	"app/internal/modules/zzitems/service"
	"app/internal/modules/zzitems/storage"
	"app/internal/modules/zzitems/transport"
)

// Module is what the app starts.
func Module() module.Module {
	return module.Module{
		Name:       "zz-items",
		Migrations: storage.Migrations,
		Start: func(app module.App) error {
			transport.Connect(app.Routes, service.New(storage.New(app.DB)))
			return nil
		},
	}
}
