package containerinstall

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/command"
)

// containerCLI is the installer's view of LXD: commands run inside a
// container, its state, and its host proxy device.
type containerCLI struct {
	runner Runner
}

// run invokes one lxc command bounded by timeout.
func (c containerCLI) run(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	return command.RunWithTimeout(ctx, c.runner, timeout, args...)
}

// exec runs cmd inside container with env applied.
func (c containerCLI) exec(ctx context.Context, container string, env map[string]string, timeout time.Duration, cmd ...string) (string, error) {
	return c.execStdin(ctx, container, env, timeout, nil, cmd...)
}

// execStdin runs cmd inside container with env applied and stdin, when
// non-nil, piped to it. A command cut off by its timeout says so.
func (c containerCLI) execStdin(ctx context.Context, container string, env map[string]string, timeout time.Duration, stdin io.Reader, cmd ...string) (string, error) {
	args := []string{"exec", container}
	for _, k := range sortedKeys(env) {
		args = append(args, "--env", k+"="+env[k])
	}
	args = append(args, "--")
	args = append(args, cmd...)
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out string
	var err error
	if stdin != nil {
		out, err = c.runner.RunStdin(tctx, stdin, args...)
	} else {
		out, err = c.runner.Run(tctx, args...)
	}
	if err != nil && tctx.Err() != nil {
		return out, fmt.Errorf("application command (limit %s): %w", timeout, tctx.Err())
	}
	return out, err
}

// state returns "running", "stopped", "frozen", or "missing".
func (c containerCLI) state(ctx context.Context, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("container name is required")
	}
	out, err := c.run(ctx, applications.ContainerControlTimeout, "info", name)
	if err != nil {
		if isMissing(err, out) {
			return "missing", nil
		}
		return "", fmt.Errorf("lxc info %s: %w; output: %s", name, err, out)
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.ToLower(line))
		if strings.HasPrefix(line, "status:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "status:")), nil
		}
	}
	return "", fmt.Errorf("could not parse state of %s from: %s", name, tail(out))
}

// waitNetwork blocks until the container has an IPv4 address, so the first
// apt-get inside the install script can reach the network.
func (c containerCLI) waitNetwork(ctx context.Context, name string) error {
	deadline := time.Now().Add(60 * time.Second)
	for {
		out, _ := c.run(ctx, applications.ContainerControlTimeout,
			"exec", name, "--", "sh", "-c", "ip -4 route get 1.1.1.1 >/dev/null 2>&1 && echo ok")
		if strings.Contains(out, "ok") {
			return nil
		}
		if time.Now().After(deadline) {
			return nil // best-effort; let the install script surface any real failure
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// ensureProxy (re)creates the host proxy device for an instance. It removes any
// existing device of the same name first so a changed port takes effect.
func (c containerCLI) ensureProxy(ctx context.Context, inst service.Instance) error {
	// Portless infrastructure has no device name and therefore no proxy to create.
	if inst.DeviceName == "" {
		return nil
	}
	if err := c.removeDevice(ctx, inst.ContainerName, inst.DeviceName); err != nil {
		return err
	}
	proto := string(inst.Protocol)
	if proto == "" {
		proto = "tcp"
	}
	bind := inst.BindAddress
	if bind == "" {
		bind = "127.0.0.1"
	}
	listen := fmt.Sprintf("%s:%s:%d", proto, bind, inst.ExternalPort)
	connect := fmt.Sprintf("%s:127.0.0.1:%d", proto, inst.InternalPort)
	args := []string{
		"config", "device", "add", inst.ContainerName, inst.DeviceName, "proxy",
		"listen=" + listen,
		"connect=" + connect,
		"bind=host",
	}
	if out, err := c.run(ctx, applications.ContainerControlTimeout, args...); err != nil {
		return fmt.Errorf("add proxy device %s (%s->%d): %w; output: %s",
			inst.DeviceName, listen, inst.InternalPort, err, out)
	}
	return nil
}

// removeDevice removes a container device; one that is already gone is fine.
func (c containerCLI) removeDevice(ctx context.Context, container, device string) error {
	if container == "" || device == "" {
		return nil
	}
	out, err := c.run(ctx, applications.ContainerControlTimeout, "config", "device", "remove", container, device)
	if err != nil {
		if isMissing(err, out) {
			return nil
		}
		return fmt.Errorf("remove device %s: %w; output: %s", device, err, out)
	}
	return nil
}

// sortedKeys returns the keys of m in order.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// isMissing reports whether a failed lxc command failed because its target
// does not exist.
func isMissing(err error, out string) bool {
	if err == nil {
		return false
	}
	l := strings.ToLower(out)
	return strings.Contains(l, "not found") || strings.Contains(l, "no such") ||
		strings.Contains(l, "doesn't exist") || strings.Contains(l, "does not exist")
}

// tail keeps the end of long command output for an error message.
func tail(s string) string {
	const max = 2000
	if len(s) <= max {
		return s
	}
	return "..." + s[len(s)-max:]
}
