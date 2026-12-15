// Package lifecycle creates, mounts, starts, stops, and deletes project
// containers through the LXD CLI.
package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/core/output"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service"
)

// Client translates lifecycle operations into LXD CLI calls.
type Client struct {
	runner        corelxd.Runner
	launchTimeout time.Duration
}

// deleteAttempt is the outcome of one `lxc delete --force`: its output, its
// error, and whether it ran out of time.
type deleteAttempt struct {
	output   string
	err      error
	timedOut bool
}

// NewClient returns a Client that runs lxc through runner and gives init and
// start launchTimeout each, or the default when launchTimeout is not positive.
func NewClient(runner corelxd.Runner, launchTimeout time.Duration) *Client {
	if launchTimeout <= 0 {
		launchTimeout = defaultLaunchTimeout
	}
	return &Client{runner: runner, launchTimeout: launchTimeout}
}

// Available reports whether the lxc CLI can be run.
func (c *Client) Available() bool {
	return c.runner.Available()
}

// Init creates a stopped container. Project storage is attached before Start,
// so a container can never become RUNNING without its durable mounts.
func (c *Client) Init(ctx context.Context, image, containerName string) error {
	if out, err := corelxd.RunWithTimeout(ctx, c.runner, c.launchTimeout, "init", image, containerName); err != nil {
		if strings.Contains(out, "No space left on device") {
			return fmt.Errorf("%w: the LXD storage pool ran out of space while unpacking the base image", service.ErrInsufficientStorage)
		}
		return fmt.Errorf("lxc init: %w; output: %s", err, initFailureOutput(out))
	}
	return nil
}

// initFailureOutput drops the image transfer progress `lxc init` prints and
// keeps the tail, where the actual error is.
func initFailureOutput(out string) string {
	var kept []string
	for _, line := range strings.FieldsFunc(out, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Retrieving image:") || strings.HasPrefix(line, "Unpacking image:") {
			continue
		}
		kept = append(kept, line)
	}
	return output.TruncateTail(strings.Join(kept, "\n"), initFailureOutputBytes)
}

// StorageSpace reports the free and total bytes of the storage pool that holds
// new containers' root disks: the pool of the default profile's root device.
func (c *Client) StorageSpace(ctx context.Context) (pool string, free, total uint64, err error) {
	out, err := corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "query", "/1.0/profiles/default")
	if err != nil {
		return "", 0, 0, fmt.Errorf("read default profile: %w; output: %s", err, out)
	}
	var profile struct {
		Devices map[string]map[string]string `json:"devices"`
	}
	if err := json.Unmarshal([]byte(out), &profile); err != nil {
		return "", 0, 0, fmt.Errorf("decode default profile: %w", err)
	}
	pool = profile.Devices["root"]["pool"]
	if pool == "" {
		return "", 0, 0, errors.New("default profile has no root disk pool")
	}

	out, err = corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "query", "/1.0/storage-pools/"+pool+"/resources")
	if err != nil {
		return "", 0, 0, fmt.Errorf("read storage pool %s: %w; output: %s", pool, err, out)
	}
	var resources struct {
		Space struct {
			Used  uint64 `json:"used"`
			Total uint64 `json:"total"`
		} `json:"space"`
	}
	if err := json.Unmarshal([]byte(out), &resources); err != nil {
		return "", 0, 0, fmt.Errorf("decode storage pool %s: %w", pool, err)
	}
	total = resources.Space.Total
	if total == 0 {
		return "", 0, 0, fmt.Errorf("storage pool %s reports no capacity", pool)
	}
	if resources.Space.Used < total {
		free = total - resources.Space.Used
	}
	return pool, free, total, nil
}

// ImageSize reports the size in bytes of the image an alias points to.
func (c *Client) ImageSize(ctx context.Context, alias string) (uint64, error) {
	out, err := corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "query", "/1.0/images/aliases/"+alias)
	if err != nil {
		return 0, fmt.Errorf("read image alias %s: %w; output: %s", alias, err, out)
	}
	var target struct {
		Target string `json:"target"`
	}
	if err := json.Unmarshal([]byte(out), &target); err != nil {
		return 0, fmt.Errorf("decode image alias %s: %w", alias, err)
	}
	if target.Target == "" {
		return 0, fmt.Errorf("image alias %s has no target", alias)
	}

	out, err = corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "query", "/1.0/images/"+target.Target)
	if err != nil {
		return 0, fmt.Errorf("read image %s: %w; output: %s", target.Target, err, out)
	}
	var image struct {
		Size uint64 `json:"size"`
	}
	if err := json.Unmarshal([]byte(out), &image); err != nil {
		return 0, fmt.Errorf("decode image %s: %w", target.Target, err)
	}
	return image.Size, nil
}

// Disk reports the host source and container path of a container's device,
// and whether the container has that device.
func (c *Client) Disk(ctx context.Context, container, deviceName string) (string, string, bool, error) {
	out, err := corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "query", "/1.0/instances/"+container)
	if err != nil {
		return "", "", false, fmt.Errorf("show container devices: %w; output: %s", err, out)
	}
	var config struct {
		Devices map[string]map[string]string `json:"devices"`
	}
	if err := json.Unmarshal([]byte(out), &config); err != nil {
		return "", "", false, fmt.Errorf("decode container devices: %w", err)
	}
	device, ok := config.Devices[deviceName]
	if !ok {
		return "", "", false, nil
	}
	return device["source"], device["path"], true, nil
}

// AttachDisk adds a disk device that mounts hostSrc at containerPath, read
// only when readonly is set.
func (c *Client) AttachDisk(ctx context.Context, container, deviceName, hostSrc, containerPath string, readonly bool) error {
	args := []string{
		"config", "device", "add", container, deviceName, "disk",
		"source=" + hostSrc,
		"path=" + containerPath,
	}
	if readonly {
		args = append(args, "readonly=true")
	}
	if out, err := corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, args...); err != nil {
		return fmt.Errorf("lxc config device add %s: %w; output: %s", deviceName, err, out)
	}
	return nil
}

// RemoveDevice removes a device from the container. A device that is not
// found counts as removed.
func (c *Client) RemoveDevice(ctx context.Context, container, deviceName string) error {
	if out, err := corelxd.RunWithTimeout(ctx, c.runner, queryTimeout, "config", "device", "remove", container, deviceName); err != nil {
		if strings.Contains(strings.ToLower(out), "not found") {
			return nil
		}
		return fmt.Errorf("remove device %s: %w; output: %s", deviceName, err, out)
	}
	return nil
}

// PullDirectory copies a legacy container directory to a local staging
// directory. A missing source is normal for providers the project never used.
func (c *Client) PullDirectory(ctx context.Context, container, source, hostTarget string) (bool, error) {
	out, err := corelxd.RunWithTimeout(ctx, c.runner, migrateTimeout, "file", "pull", "--recursive", container+source, hostTarget)
	if err == nil {
		return true, nil
	}
	lower := strings.ToLower(out)
	if strings.Contains(lower, "file does not exist") || strings.Contains(lower, "no such file") ||
		strings.Contains(lower, "not found") {
		return false, nil
	}
	return false, fmt.Errorf("pull %s from %s: %w; output: %s", source, container, err, out)
}

// Mounted reports whether containerPath is a mount point inside the
// container. A check that fails without output means an ordinary directory.
func (c *Client) Mounted(ctx context.Context, container, containerPath string) (bool, error) {
	queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	out, err := c.runner.Run(queryCtx, "exec", container, "--", "mountpoint", "-q", containerPath)
	if err == nil {
		return true, nil
	}
	if ctxErr := queryCtx.Err(); ctxErr != nil {
		return false, fmt.Errorf("verify mount %s: %w", containerPath, ctxErr)
	}
	if strings.TrimSpace(out) == "" {
		return false, nil
	}
	return false, fmt.Errorf("verify mount %s: %w; output: %s", containerPath, err, out)
}

// Busy reports whether a host-side agent invocation is currently executing in
// the project. This is the same signal the legacy shell upgrader used.
func (c *Client) Busy(ctx context.Context, container string) (bool, error) {
	pattern := regexp.QuoteMeta("lxc exec " + container + " --")
	cmd := exec.CommandContext(ctx, "pgrep", "-f", "--", pattern)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("detect active agent process: %w", err)
}

// EnsureBootAutostart sets boot.autostart on the container unless it is
// already true.
func (c *Client) EnsureBootAutostart(ctx context.Context, containerName string) error {
	lctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	cur, _ := c.runner.Run(lctx, "config", "get", containerName, "boot.autostart")
	if strings.TrimSpace(cur) == "true" {
		return nil
	}
	if out, err := c.runner.Run(lctx, "config", "set", containerName, "boot.autostart", "true"); err != nil {
		return fmt.Errorf("set boot.autostart: %w; output: %s", err, out)
	}
	return nil
}

// Start starts the container within the launch timeout. A container that is
// already running counts as started. When the CLI runs out of time but ctx has
// not, it waits for the daemon to report the container running instead of
// starting it again.
func (c *Client) Start(ctx context.Context, containerName string) error {
	startCtx, cancel := context.WithTimeout(ctx, c.launchTimeout)
	out, err := c.runner.Run(startCtx, "start", containerName)
	startErr := startCtx.Err()
	cancel()
	if err == nil || strings.Contains(out, "is already running") {
		return nil
	}
	if startErr != nil {
		// Killing the CLI does not cancel the daemon's start operation.
		if ctx.Err() == nil && c.waitForRunning(ctx, containerName) {
			return nil
		}
		err = errors.Join(startErr, err)
	}
	return fmt.Errorf("lxc start: %w; output: %s", err, out)
}

// waitForRunning gives an in-flight daemon operation time to settle: it polls
// the container's state every second, for up to startVerifyTimeout, and
// reports whether it became running.
func (c *Client) waitForRunning(ctx context.Context, containerName string) bool {
	ctx, cancel := context.WithTimeout(ctx, startVerifyTimeout)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		state, err := c.State(ctx, containerName)
		if err == nil && state == service.ContainerStateRunning {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
	return false
}

// Stop stops the container, forcing the stop when a graceful one fails. A
// container that is missing or already stopped counts as stopped.
func (c *Client) Stop(ctx context.Context, containerName string) error {
	if out, err := corelxd.RunWithTimeout(ctx, c.runner, stopTimeout, "stop", containerName); err != nil {
		if strings.Contains(out, "not found") || strings.Contains(out, "is already stopped") {
			return nil
		}
		// Graceful shutdown needs the container's init to cooperate — a
		// workspace thrashing at its resource caps may never respond.
		// Escalate to a host-side kill so Stop always regains control.
		if fout, ferr := corelxd.RunWithTimeout(ctx, c.runner, stopTimeout, "stop", "--force", containerName); ferr != nil {
			return fmt.Errorf("lxc stop: %w; output: %s (force follow-up: %s)", err, out, fout)
		}
	}
	return nil
}

// Restart force-restarts the container: a host-kernel kill of the process
// tree plus a fresh boot, requiring no cooperation from inside. This is the
// regain-control path for a workspace wedged at its resource limits.
func (c *Client) Restart(ctx context.Context, containerName string) error {
	if out, err := corelxd.RunWithTimeout(ctx, c.runner, restartTimeout, "restart", "--force", containerName); err != nil {
		return fmt.Errorf("lxc restart --force: %w; output: %s", err, out)
	}
	return nil
}

// Delete force-deletes the container. It does nothing when lxc is not
// available, and a container that is not found counts as deleted, as does one
// the daemon finishes deleting after the CLI ran out of time.
func (c *Client) Delete(ctx context.Context, containerName string) error {
	if !c.runner.Available() {
		return nil
	}
	attempt := c.forceDelete(ctx, containerName)
	if attempt.err != nil {
		if strings.Contains(attempt.output, "not found") {
			return nil
		}
		if attempt.timedOut {
			missing, stateErr := c.missingAfterDeleteTimeout(ctx, containerName)
			if stateErr == nil && missing {
				return nil
			}
			if stateErr != nil {
				return fmt.Errorf("lxc delete: %w; output: %s; verify state: %v", attempt.err, attempt.output, stateErr)
			}
		}
		return fmt.Errorf("lxc delete: %w; output: %s", attempt.err, attempt.output)
	}
	return nil
}

// forceDelete runs one `lxc delete --force` bounded by deleteTimeout and
// records whether it ran out of time.
func (c *Client) forceDelete(ctx context.Context, containerName string) deleteAttempt {
	deleteCtx, cancel := context.WithTimeout(ctx, deleteTimeout)
	output, err := c.runner.Run(deleteCtx, "delete", "--force", containerName)
	timedOut := errors.Is(deleteCtx.Err(), context.DeadlineExceeded)
	cancel()
	return deleteAttempt{output: output, err: err, timedOut: timedOut}
}

// missingAfterDeleteTimeout reports whether the container is gone after a
// delete ran out of time. The LXD daemon can finish an asynchronous delete
// after the lxc client exceeds its deadline. Reconcile the actual instance
// state before reporting a false failure like the 0.3.0 video-editing upgrade.
func (c *Client) missingAfterDeleteTimeout(ctx context.Context, containerName string) (bool, error) {
	stateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), queryTimeout)
	defer cancel()
	state, err := c.State(stateCtx, containerName)
	return state == service.ContainerStateMissing, err
}

// State reads the container's state from the Status line of `lxc info`. A
// container that is not found is missing, and the state is unknown when lxc
// is not available or reports no status it recognises.
//
// Every agent run reads the state before it starts, so a failed read is tried
// again once while ctx allows. On a host stalled on disk the lxc client alone
// can take seconds to start, and one slow read must not fail the run.
func (c *Client) State(ctx context.Context, containerName string) (service.ContainerState, error) {
	if !c.runner.Available() {
		return service.ContainerStateUnknown, nil
	}
	var out string
	var err error
	for attempt := 0; attempt < stateAttempts; attempt++ {
		out, err = c.info(ctx, containerName)
		if err == nil {
			break
		}
		if strings.Contains(out, "not found") || strings.Contains(out, "doesn't exist") {
			return service.ContainerStateMissing, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return service.ContainerStateUnknown, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Status:") {
			status := strings.TrimSpace(strings.TrimPrefix(line, "Status:"))
			switch strings.ToUpper(status) {
			case "RUNNING":
				return service.ContainerStateRunning, nil
			case "STOPPED":
				return service.ContainerStateStopped, nil
			case "FROZEN":
				return service.ContainerStateFrozen, nil
			default:
				return service.ContainerStateUnknown, nil
			}
		}
	}
	return service.ContainerStateUnknown, nil
}

// info runs one `lxc info` bounded by stateTimeout and returns its output. A
// read that ran out of its own time says so, since the killed client's error
// alone ("signal: killed") does not.
func (c *Client) info(ctx context.Context, containerName string) (string, error) {
	infoCtx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()
	out, err := c.runner.Run(infoCtx, "info", containerName)
	if err == nil {
		return out, nil
	}
	if ctx.Err() == nil && errors.Is(infoCtx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("no answer within %s: %w", stateTimeout, err)
	}
	return out, fmt.Errorf("lxc info: %w; output: %s", err, out)
}
