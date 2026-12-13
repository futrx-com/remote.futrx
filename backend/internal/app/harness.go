package app

import (
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnesstransport "github.com/futrx-com/remote.futrx.com/internal/features/harness/transport"
)

// newHarnessRoutes builds the harness routes and the sign-in status socket
// over the providers' bindings. Every login the routes start, submit, or
// cancel is recorded in recorder. Without the auth service every caller is
// treated as an administrator.
func newHarnessRoutes(
	deps Dependencies,
	bindings []harnessauth.Binding,
	recorder coreaudit.Recorder,
) (*harnesstransport.Handler, *harnesstransport.Socket) {
	audited := make([]harnessauth.Binding, len(bindings))
	for i, binding := range bindings {
		audited[i] = binding.WithAudit(recorder)
	}
	handler := harnesstransport.New(harnesstransport.Services{
		Bindings:      audited,
		Modules:       deps.Services.Harnesses,
		AccountAccess: deps.Services.AccountAccess,
		Capabilities:  deps.Services.HarnessCapabilities,
		Quota:         deps.Services.HarnessQuota,
		Skills:        deps.Services.Skills,
	}, harnesstransport.Config{
		AuthenticationDisabled: deps.Services.Auth == nil,
		SessionToken:           sessionToken,
	})
	return handler, harnesstransport.NewSocket(bindings, deps.Services.AccountAccess)
}
