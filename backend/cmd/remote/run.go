package main

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	runtransport "github.com/futrx-com/remote.futrx.com/internal/modules/run/transport"
)

// openCLISockets connects private CLI listeners to container lifecycle events.
// No CLI handlers are registered on Remote's public HTTP server.
func openCLISockets(s serverServices) *runtransport.Sockets {
	completions := runservice.NewCompletions(s.ChatAccess, s.Prompt, s.Projects, s.Auth)
	sockets := runtransport.NewSockets(completions, project.ContainerRootHostUID)
	s.Projects.SetWorkspaceSockets(sockets)
	return sockets
}
