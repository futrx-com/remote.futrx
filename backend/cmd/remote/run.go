package main

import (
	"context"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	runtransport "github.com/futrx-com/remote.futrx.com/internal/modules/run/transport"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/modules/usage/service"
)

// appRunTelemetry preserves account usage and actor attribution without
// exposing private conversation IDs or titles in Remote's dashboards.
type appRunTelemetry struct {
	audit coreaudit.Recorder
	usage runservice.UsageRecorder
}

// Record attributes activity to the installed application or owning project.
func (t appRunTelemetry) Record(ctx context.Context, e coreaudit.Entry) {
	projectID, _ := e.Meta["projectId"].(string)
	instance, _ := e.Meta["applicationInstanceId"].(string)
	e.Target = coreaudit.Target{Type: coreaudit.TargetProject, ID: projectID}
	if instance != "" {
		e.Target = coreaudit.Target{Type: coreaudit.TargetApplication, ID: instance}
	}
	delete(e.Meta, "chatId")
	t.audit.Record(ctx, e)
}

// RecordRun keeps costs in the ledger without a link to a chat.
func (t appRunTelemetry) RecordRun(ctx context.Context, event usageservice.RunEvent) {
	event.Private = true
	event.ChatID = ""
	t.usage.RecordRun(ctx, event)
}

// openCLISockets connects private CLI listeners to container lifecycle events.
// No CLI handlers are registered on Remote's public HTTP server.
func openCLISockets(s serverServices) *runtransport.Sockets {
	completions := runservice.NewCompletions(s.FutrxChats, s.Projects, s.Auth)
	sockets := runtransport.NewSockets(completions, project.ContainerRootHostUID)
	s.Projects.SetWorkspaceSockets(sockets)
	return sockets
}
