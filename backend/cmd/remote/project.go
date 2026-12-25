package main

import (
	"context"
	"net/http"

	projecttransport "github.com/futrx-com/remote.futrx.com/internal/modules/project/transport"
)

// newProjectRoutes returns the project routes, which also serve the
// project hosts: an application's origin, its usage, its share links, and its
// protected secrets.
func newProjectRoutes(deps httpDependencies, applications projecttransport.ApplicationsRoute, usage projecttransport.UsageRoute, shares projecttransport.SharesRoute, vault projecttransport.VaultRoute) *projecttransport.Handler {
	config := projecttransport.Config{
		PublicHostname:         deps.PublicHostname,
		AuthenticationDisabled: deps.Services.Auth == nil,
		Applications:           applications,
		Usage:                  usage,
		Shares:                 shares,
		Vault:                  vault,
	}
	if deps.Services.Applications != nil {
		installed := deps.Services.Applications
		config.ApplicationSubdomain = func(ctx context.Context, id, label string) (string, bool, error) {
			target, available, err := installed.ProjectWebTargetBySubdomain(ctx, id, label)
			return target.Subdomain, available, err
		}
	}
	if deps.Services.Users != nil {
		config.Members = deps.Services.Users
	}
	return projecttransport.New(deps.Services.Projects, config)
}

// sendProjectError answers a project service error as the project routes
// answer it, for the chat searches that list the caller's projects.
func sendProjectError(w http.ResponseWriter, err error) {
	projecttransport.SendError(w, err)
}
