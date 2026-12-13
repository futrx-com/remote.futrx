package app

import (
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	harnessbuiltin "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/builtin"
	harnessprocess "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/skillfolders"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	harnessskills "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/skills"
	harnesstransport "github.com/futrx-com/remote.futrx.com/internal/features/harness/transport"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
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

// CompiledHarnesses returns the catalog of the harness CLIs compiled into
// Remote for host. cmd/remote builds the server's own; pkg/harnesstest hands
// it to the tests of other features, which may not import the harness
// integrations.
func CompiledHarnesses(host coreconfig.Host) (*harnessmodule.Catalog, error) {
	return harnessbuiltin.NewCatalog(host)
}

// newHarnessLauncher returns the launcher that runs the providers' login
// commands, starting each from environ.
func newHarnessLauncher(environ []string) *harnessprocess.Launcher {
	return harnessprocess.New(func() []string {
		return environ
	})
}

// newSkillCatalog returns the skill catalog over the harness runtime, which
// scans the skill folders on disk and answers for projects the caller may
// see.
func newSkillCatalog(
	runtime *harnessmodule.Runtime,
	projects *projectservice.Service,
	auth *authservice.Service,
) *harnessskills.Catalog {
	return harnessskills.NewCatalog(runtime, skillfolders.Scanner{}, projects, auth)
}
