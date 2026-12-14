// Package listeners discovers externally reachable TCP listeners inside
// project containers.
package listeners

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service"
)

// Scanner discovers container applications from listening TCP sockets.
type Scanner struct {
	runner corelxd.Runner
}

// NewScanner returns a listener scanner backed by runner.
func NewScanner(runner corelxd.Runner) *Scanner {
	return &Scanner{runner: runner}
}

// List returns every externally reachable TCP listener inside the container,
// one per port and sorted by port, so the UI's Browser drawer can offer them
// as a pick list. It relies on `ss -tlnHp` (iproute2, always present on the
// base image) and filters out loopback bindings — those are invisible to
// Caddy because the reverse_proxy targets <slug>.lxd:<port>, not 127.0.0.1.
func (s *Scanner) List(ctx context.Context, containerName string) ([]service.ContainerApp, error) {
	if !s.runner.Available() {
		return nil, corelxd.ErrUnavailable
	}
	// -t TCP, -l listening, -n numeric, -H no header, -p process info.
	// We accept the inevitable non-zero exit if ss isn't installed (the
	// base image always has iproute2, but a stripped derivative might not).
	out, err := corelxd.RunWithTimeout(ctx, s.runner, listenersTimeout, "exec", containerName, "--", "ss", "-tlnHp")
	if err != nil {
		return nil, fmt.Errorf("ss in container: %w; output: %s", err, out)
	}
	return parseSS(out), nil
}

// parseSS walks `ss -tlnHp` output and emits one ContainerApp per
// externally-reachable port. Duplicate ports (IPv4 + IPv6 of the same
// process) collapse into one entry — we prefer the IPv4 row but if only
// IPv6 exists we keep it.
func parseSS(raw string) []service.ContainerApp {
	type slot struct {
		app    service.ContainerApp
		isIPv4 bool
	}
	byPort := map[int]slot{}

	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		// State Recv-Q Send-Q Local-Address:Port Peer-Address:Port [users:...]
		if len(fields) < 4 {
			continue
		}
		host, port, ok := corelxd.SplitListenerAddr(fields[3])
		if !ok {
			continue
		}
		if isLoopback(host) {
			continue
		}

		isV4 := !strings.Contains(host, ":")
		app := service.ContainerApp{
			Port:    port,
			Address: host,
		}
		if len(fields) >= 6 {
			app.Process, app.PID = parseUsers(strings.Join(fields[5:], " "))
		}

		// Keep one entry per port, preferring IPv4 over IPv6 for nicer
		// display ("0.0.0.0:3000" vs "[::]:3000").
		if cur, exists := byPort[port]; exists {
			if cur.isIPv4 {
				continue
			}
		}
		byPort[port] = slot{app: app, isIPv4: isV4}
	}

	out := make([]service.ContainerApp, 0, len(byPort))
	for _, s := range byPort {
		out = append(out, s.app)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// isLoopback reports whether host is an IPv4 loopback (127.x.x.x) or the IPv6
// loopback ::1.
func isLoopback(host string) bool {
	if host == "" {
		return false
	}
	if host == "::1" {
		return true
	}
	return strings.HasPrefix(host, "127.")
}

// parseUsers extracts the first process name + pid from a column like
// `users:(("node",pid=1234,fd=20),("node",pid=1235,fd=21))`.
func parseUsers(s string) (string, int) {
	q := strings.Index(s, "\"")
	if q < 0 {
		return "", 0
	}
	rest := s[q+1:]
	q2 := strings.Index(rest, "\"")
	if q2 < 0 {
		return "", 0
	}
	name := rest[:q2]
	pidIdx := strings.Index(rest, "pid=")
	if pidIdx < 0 {
		return name, 0
	}
	pidStr := rest[pidIdx+4:]
	end := strings.IndexAny(pidStr, ",) ")
	if end < 0 {
		return name, 0
	}
	pid, _ := strconv.Atoi(pidStr[:end])
	return name, pid
}
