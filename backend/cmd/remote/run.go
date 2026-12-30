package main

import (
	"net/http"

	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	runtransport "github.com/futrx-com/remote.futrx.com/internal/modules/run/transport"
)

// cliSessions accepts delegated credentials exclusively for catalog and
// completion requests. The standard middleware still resolves current roles and access.
type cliSessions struct {
	coremiddleware.Sessions
	cli *runtransport.CLI
}

// newCLISessions shares the same grant registry between sessions and routes.
func newCLISessions(s serverServices) cliSessions {
	return cliSessions{newBrowserSessions(s.Auth), &runtransport.CLI{Completions: runservice.NewCompletions(s.ChatAccess, s.Prompt, s.Projects)}}
}

// Session uses browser authentication for every other request.
func (s cliSessions) Session(r *http.Request) (string, string, error) {
	if r.URL.EscapedPath() == r.URL.Path && ((r.Method == http.MethodPost && r.URL.Path == run.CLICompletionRoute) || (r.Method == http.MethodGet && r.URL.Path == run.CLICatalogRoute)) {
		email, err := s.cli.Owner(r)
		return email, "", err
	}
	return s.Sessions.Session(r)
}
