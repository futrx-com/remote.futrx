// Package runtimeassets publishes provider-selected runtime assets inside
// project containers.
package runtimeassets

import (
	"context"
	"fmt"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service"
)

// Adapter publishes the selected provider's non-secret runtime configuration.
// Content is declared by the provider profile and verified on every
// preparation because both the asset and marker live in a root-writable
// provider home.
type Adapter struct {
	runner    corelxd.Runner
	publisher *corelxd.Publisher
}

// NewAdapter returns a runtime-asset adapter backed by shared container
// dependencies.
func NewAdapter(runner corelxd.Runner, publisher *corelxd.Publisher) *Adapter {
	return &Adapter{runner: runner, publisher: publisher}
}

// Ensure publishes every selected asset to the project container.
func (a *Adapter) Ensure(
	ctx context.Context,
	containerName string,
	assetsToPublish []service.RuntimeAsset,
) error {
	if len(assetsToPublish) == 0 {
		return nil
	}
	if !a.runner.Available() {
		return corelxd.ErrUnavailable
	}

	dctx, cancel := context.WithTimeout(ctx, ensureTimeout)
	defer cancel()
	created := make(map[string]struct{}, len(assetsToPublish))
	for _, asset := range assetsToPublish {
		asset = asset.Resolved()
		if _, exists := created[asset.Directory]; !exists {
			out, err := a.runner.Run(dctx, "exec", containerName, "--",
				"install", "-d", "-m", asset.DirectoryMode, asset.Directory)
			if err != nil {
				return fmt.Errorf("mkdir %s: %w; output: %s", asset.Directory, err, out)
			}
			created[asset.Directory] = struct{}{}
		}

		if err := a.publisher.PushVerified(
			ctx,
			containerName,
			asset.Content,
			asset.HashPath,
			asset.Mode,
			asset.Path,
		); err != nil {
			return err
		}
	}
	return nil
}
