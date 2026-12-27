// Package baseimage translates image-building operations into container
// runtime commands.
package baseimage

import (
	"context"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service/image"
)

// Client is the command adapter for the base-image application workflow.
type Client struct {
	runner corelxd.Runner
}

// NewClient returns a base-image runtime backed by runner.
func NewClient(runner corelxd.Runner) *Client {
	return &Client{runner: runner}
}

// Available reports whether the runner can reach the container runtime.
func (c *Client) Available() bool {
	return c.runner.Available()
}

// DeleteContainer force-deletes containerName, stopping it first if it is
// running.
func (c *Client) DeleteContainer(ctx context.Context, containerName string) (string, error) {
	return c.runner.Run(ctx, "delete", "--force", containerName)
}

// LaunchContainer creates and starts containerName from sourceImage.
func (c *Client) LaunchContainer(ctx context.Context, sourceImage, containerName string) (string, error) {
	return c.runner.Run(ctx, "launch", sourceImage, containerName)
}

// ExecuteScript runs script with bash inside containerName.
func (c *Client) ExecuteScript(ctx context.Context, containerName, script string) (string, error) {
	return c.runner.Run(ctx, "exec", containerName, "--", "bash", "-c", script)
}

// StopContainer stops containerName.
func (c *Client) StopContainer(ctx context.Context, containerName string) (string, error) {
	return c.runner.Run(ctx, "stop", containerName)
}

// PublishImage publishes the stopped containerName as an uncompressed image
// under alias with the given description and recipe fingerprint.
func (c *Client) PublishImage(
	ctx context.Context,
	containerName,
	alias,
	description,
	fingerprint string,
) (string, error) {
	// --compression none: LXD's default gzip pack of the multi-GB rootfs is
	// far slower than the publish timeout on single-vCPU hosts, killing the
	// build (see #40). The published image only ever lives on this host via
	// `lxd launch`, so compression buys nothing except CPU time and slower
	// starts. Disabling it brings publish from a multi-hour gzip pack down to
	// ~1 minute even on one core.
	return c.runner.Run(
		ctx,
		"publish",
		containerName,
		"--alias",
		alias,
		"--compression",
		"none",
		"description="+description,
		image.FingerprintProperty+"="+fingerprint,
	)
}
