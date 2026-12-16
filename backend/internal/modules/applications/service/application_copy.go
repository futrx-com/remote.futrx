package service

import (
	"maps"
	"slices"
)

// cloneApplication gives callers independent metadata. The value copy covers
// scalar fields. Clone each mutable reference, including those inside slices.
func cloneApplication(app Application) Application {
	app.Scopes = slices.Clone(app.Scopes)
	app.Env = slices.Clone(app.Env)
	app.Skills = slices.Clone(app.Skills)
	app.Permissions = slices.Clone(app.Permissions)
	app.Web = clonePointer(app.Web)
	app.Socket = clonePointer(app.Socket)
	app.Backend = clonePointer(app.Backend)

	app.HostTools = slices.Clone(app.HostTools)
	for i := range app.HostTools {
		tool := &app.HostTools[i]
		tool.VersionArgs = slices.Clone(tool.VersionArgs)
		tool.Downloads = maps.Clone(tool.Downloads)
	}
	app.Service = clonePointer(app.Service)
	if app.Service != nil {
		app.Service.Command = slices.Clone(app.Service.Command)
		app.Service.Environment = slices.Clone(app.Service.Environment)
	}
	app.UI = clonePointer(app.UI)
	if app.UI != nil {
		app.UI.Styles = slices.Clone(app.UI.Styles)
		app.UI.Views = maps.Clone(app.UI.Views)
	}
	app.Container = clonePointer(app.Container)
	if app.Container != nil {
		app.Container.Commands = slices.Clone(app.Container.Commands)
	}
	app.Publishers = slices.Clone(app.Publishers)
	for i := range app.Publishers {
		app.Publishers[i].Events = slices.Clone(app.Publishers[i].Events)
	}
	app.Subscriptions = slices.Clone(app.Subscriptions)
	for i := range app.Subscriptions {
		app.Subscriptions[i].Events = slices.Clone(app.Subscriptions[i].Events)
	}
	return app
}

// clonePointer copies an optional descriptor, leaving nested references to the caller.
func clonePointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	value := *p
	return &value
}
