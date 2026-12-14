// Package credentials implements LXD and host-filesystem credential transfer
// mechanics for the container credential application service.
package credentials

import (
	"context"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service"
)

// Adapter performs bidirectional credential transfer between the host's
// canonical files and their provider-defined container destinations.
type Adapter struct {
	files       fileSynchronizer
	directories directorySynchronizer
}

// NewAdapter returns an Adapter that transfers credentials through runner.
func NewAdapter(runner corelxd.Runner) *Adapter {
	adapter := &Adapter{files: fileSynchronizer{runner: runner}}
	adapter.directories = directorySynchronizer{
		runner: runner,
		files:  &adapter.files,
	}
	return adapter
}

// EnsureFiles pushes a fixed set of host credential files into the container.
func (a *Adapter) EnsureFiles(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	return a.files.ensure(ctx, containerName, spec)
}

// EnsureDirectory pushes the files of a host credential directory into the
// container.
func (a *Adapter) EnsureDirectory(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	return a.directories.ensure(ctx, containerName, spec)
}

// SyncFilesFromContainer pulls a fixed set of credential files from the
// container back to the host.
func (a *Adapter) SyncFilesFromContainer(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	return a.files.syncFromContainer(ctx, containerName, spec)
}

// SyncDirectoryFromContainer pulls the files of a container credential
// directory back to the host.
func (a *Adapter) SyncDirectoryFromContainer(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	return a.directories.syncFromContainer(ctx, containerName, spec)
}
