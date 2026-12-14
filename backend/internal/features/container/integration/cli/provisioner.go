// Package cli translates agent CLI operations into LXD commands.
package cli

import (
	"context"
	"strings"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/cli"
)

// Client performs raw CLI queries and mutations inside project containers.
type Client struct {
	runner corelxd.Runner
}

var _ cli.Runtime = (*Client)(nil)

// NewClient returns a CLI runtime that runs its commands through runner.
func NewClient(runner corelxd.Runner) *Client {
	return &Client{runner: runner}
}

// Available reports whether the runner can reach the container runtime.
func (c *Client) Available() bool {
	return c.runner.Available()
}

// Version runs binary with arguments in containerName, bounded by
// versionTimeout, and returns what it printed.
func (c *Client) Version(ctx context.Context, containerName, binary string, arguments ...string) (string, error) {
	commandArgs := []string{"exec", containerName, "--", binary}
	commandArgs = append(commandArgs, arguments...)
	return corelxd.RunWithTimeout(ctx, c.runner, versionTimeout, commandArgs...)
}

// CommandExists reports whether which finds commandName in containerName
// within queryTimeout.
func (c *Client) CommandExists(ctx context.Context, containerName, commandName string) bool {
	_, err := corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "exec", containerName, "--", "which", commandName)
	return err == nil
}

// InstallRunning reports whether an npm install of packageName is running in
// containerName, checked with pgrep within queryTimeout.
func (c *Client) InstallRunning(ctx context.Context, containerName, packageName string) bool {
	out, err := corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "exec", containerName, "--",
		"pgrep", "-f", "npm install.*"+packageName)
	return err == nil && strings.TrimSpace(out) != ""
}

// InstallNPM installs npmPackage globally with npm in containerName, bounded
// only by ctx.
func (c *Client) InstallNPM(ctx context.Context, containerName, npmPackage string) (string, error) {
	return c.runner.Run(ctx, "exec", containerName, "--",
		"npm", "install", "-g", npmPackage, "--silent")
}

// Repair runs script with bash in containerName, bounded only by ctx.
func (c *Client) Repair(ctx context.Context, containerName, script string) (string, error) {
	return c.runner.Run(ctx, "exec", containerName, "--", "bash", "-c", script)
}
