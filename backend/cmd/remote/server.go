package main

import (
	"os"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/server"
	"github.com/futrx-com/remote.futrx.com/internal/modules/server/integration/hostinfo"
	"github.com/futrx-com/remote.futrx.com/internal/modules/server/integration/updatecli"
	"github.com/futrx-com/remote.futrx.com/internal/modules/server/integration/versiontelemetry"
	serverservice "github.com/futrx-com/remote.futrx.com/internal/modules/server/service"
	servertransport "github.com/futrx-com/remote.futrx.com/internal/modules/server/transport"
)

// newServerRoutes returns the server routes: version, updates, and telemetry.
func newServerRoutes(deps httpDependencies) *servertransport.Handler {
	return servertransport.New(deps.Services.Server)
}

// newServerService opens the server module: the running version and the
// checkout it updates, its update runs and version reports under the data
// directory, the host's update command and resource readings, and the weekly
// version telemetry. Terminal update events go to deps.UpdateLifecycle.
func newServerService(deps serviceDependencies, auditLog coreaudit.Recorder) *serverservice.Service {
	return serverservice.Open(
		serverservice.Config{
			Version:       deps.CurrentVersion,
			InstallDir:    deps.InstallDir,
			DataDir:       deps.DataDir,
			WorkspaceRoot: deps.WorkspaceRoot,
		},
		updatecli.New(),
		deps.UpdateLifecycle,
		hostinfo.New(os.DirFS("/")),
		versiontelemetry.New(server.TelemetryEndpoint, server.TelemetryTimeout),
		serverservice.WithAudit(auditLog),
	)
}
