package service

import (
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// cloneApplication keeps the registry's catalog snapshot immutable to callers.
// Application contains slices, maps, and pointers at several levels, so a
// struct copy alone would let a List or Get caller change later reads.
func cloneApplication(application Application) Application {
	cloned := application
	// Keep executable bytes confined to the catalog and backend host.
	cloned.hostBinary = nil
	cloned.HostTools = cloneHostTools(application.HostTools)
	cloned.Scopes = cloneSlice(application.Scopes)
	cloned.Env = cloneSlice(application.Env)
	cloned.Service = cloneApplicationService(application.Service)
	if application.Web != nil {
		web := *application.Web
		cloned.Web = &web
	}
	if application.FutrxApp != nil {
		futrxApp := *application.FutrxApp
		cloned.FutrxApp = &futrxApp
	}
	if application.Socket != nil {
		socket := *application.Socket
		cloned.Socket = &socket
	}
	cloned.UI = cloneApplicationUI(application.UI)
	cloned.Backend = cloneApplicationBackend(application.Backend)
	cloned.Publishers = clonePublishers(application.Publishers)
	cloned.Subscriptions = cloneSubscriptions(application.Subscriptions)
	cloned.Container = cloneApplicationContainer(application.Container)
	cloned.Skills = cloneSlice(application.Skills)
	cloned.Permissions = cloneSlice(application.Permissions)
	return cloned
}

// cloneHostTools copies host tools with their arguments and downloads.
func cloneHostTools(tools []HostTool) []HostTool {
	if tools == nil {
		return nil
	}
	cloned := make([]HostTool, len(tools))
	for i, tool := range tools {
		cloned[i] = tool
		cloned[i].VersionArgs = cloneSlice(tool.VersionArgs)
		if tool.Downloads != nil {
			cloned[i].Downloads = make(map[string]HostToolDownload, len(tool.Downloads))
			for architecture, download := range tool.Downloads {
				cloned[i].Downloads[architecture] = download
			}
		}
	}
	return cloned
}

// cloneApplicationService copies a service with its command and environment.
func cloneApplicationService(service *ApplicationService) *ApplicationService {
	if service == nil {
		return nil
	}
	cloned := *service
	cloned.Command = cloneSlice(service.Command)
	cloned.Environment = cloneSlice(service.Environment)
	return &cloned
}

// cloneApplicationUI copies a UI descriptor with its styles and views.
func cloneApplicationUI(ui *ApplicationUI) *ApplicationUI {
	if ui == nil {
		return nil
	}
	cloned := *ui
	cloned.Styles = cloneSlice(ui.Styles)
	if ui.Views != nil {
		cloned.Views = make(map[string]string, len(ui.Views))
		for name, file := range ui.Views {
			cloned.Views[name] = file
		}
	}
	return &cloned
}

// cloneApplicationBackend copies a backend descriptor.
func cloneApplicationBackend(backend *ApplicationBackend) *ApplicationBackend {
	if backend == nil {
		return nil
	}
	cloned := *backend
	return &cloned
}

// clonePublishers copies publisher declarations with their events.
func clonePublishers(publishers []api.PublisherDeclaration) []api.PublisherDeclaration {
	if publishers == nil {
		return nil
	}
	cloned := make([]api.PublisherDeclaration, len(publishers))
	for i, publisher := range publishers {
		cloned[i] = publisher
		cloned[i].Events = cloneSlice(publisher.Events)
	}
	return cloned
}

// cloneSubscriptions copies subscriptions with their events.
func cloneSubscriptions(subscriptions []api.Subscription) []api.Subscription {
	if subscriptions == nil {
		return nil
	}
	cloned := make([]api.Subscription, len(subscriptions))
	for i, subscription := range subscriptions {
		cloned[i] = subscription
		cloned[i].Events = cloneSlice(subscription.Events)
	}
	return cloned
}

// cloneApplicationContainer copies a container descriptor with its commands.
func cloneApplicationContainer(container *ApplicationContainer) *ApplicationContainer {
	if container == nil {
		return nil
	}
	cloned := *container
	cloned.Commands = cloneSlice(container.Commands)
	return &cloned
}

// cloneSlice copies a slice, keeping nil as nil.
func cloneSlice[T any](values []T) []T {
	if values == nil {
		return nil
	}
	cloned := make([]T, len(values))
	copy(cloned, values)
	return cloned
}
