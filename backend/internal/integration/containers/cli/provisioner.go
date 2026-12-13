// Package cli translates agent CLI operations into LXD commands.
package cli

import (
	"context"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/command"
	servicecli "github.com/futrx-com/remote.futrx.com/internal/service/container/cli"
)

// queryTimeout bounds a quick probe, such as which or pgrep, and
// versionTimeout a CLI's version query: a Node CLI can take several seconds
// to start, more the first time after an install, and a version query that
// times out reads as a missing CLI, which is installed again.
const (
	queryTimeout   = 10 * time.Second
	versionTimeout = 30 * time.Second
)

// Client performs raw CLI queries and mutations inside project containers.
type Client struct {
	runner command.Runner
}

var _ servicecli.Runtime = (*Client)(nil)

func NewClient(runner command.Runner) *Client {
	return &Client{runner: runner}
}

func (c *Client) Available() bool {
	return c.runner.Available()
}

func (c *Client) Version(ctx context.Context, containerName, binary string, arguments ...string) (string, error) {
	commandArgs := []string{"exec", containerName, "--", binary}
	commandArgs = append(commandArgs, arguments...)
	return command.RunWithTimeout(ctx, c.runner, versionTimeout, commandArgs...)
}

func (c *Client) CommandExists(ctx context.Context, containerName, commandName string) bool {
	_, err := command.RunWithTimeout(ctx, c.runner, queryTimeout, "exec", containerName, "--", "which", commandName)
	return err == nil
}

func (c *Client) InstallRunning(ctx context.Context, containerName, packageName string) bool {
	out, err := command.RunWithTimeout(ctx, c.runner, queryTimeout, "exec", containerName, "--",
		"pgrep", "-f", "npm install.*"+packageName)
	return err == nil && strings.TrimSpace(out) != ""
}

func (c *Client) InstallNPM(ctx context.Context, containerName, npmPackage string) (string, error) {
	return c.runner.Run(ctx, "exec", containerName, "--",
		"npm", "install", "-g", npmPackage, "--silent")
}

func (c *Client) Repair(ctx context.Context, containerName, script string) (string, error) {
	return c.runner.Run(ctx, "exec", containerName, "--", "bash", "-c", script)
}
