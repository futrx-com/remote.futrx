// Package applicationstack builds the application installer and port allocator
// shared by the server and workspace upgrades.
package applicationstack

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/cmd/migrate/releases/0.50.0/ownership"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/hostports"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/hosttools"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// Containers is the container side of the applications module:
// the installer that realizes installed copies in LXD containers and the host
// port allocator for their proxy devices.
type Containers struct {
	Installer *containerinstall.Installer
	Ports     *hostports.Allocator
}

// New builds the installer over runner, reading scripts
// and skills from catalog, with the host tools an application declares
// installed beneath dataDir rather than into the host's own package set, and
// the host port allocator. Callers that run FutrX apps also name the
// public host with the installer's WithPublicHost.
func New(runner containerinstall.Runner, catalog *applicationsservice.Catalog, dataDir string) Containers {
	hostTools := hosttools.New(dataDir, hosttools.NewDownloader(http.DefaultClient, applications.HostToolDownloadIdleTimeout))
	return Containers{
		Installer: containerinstall.New(runner, catalog, hostTools, ownership.Pending(dataDir, runner)),
		Ports:     hostports.New(),
	}
}
