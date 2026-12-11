package backendhost

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// leftoverBackend is a running backend process that this server did not
// start, with the executable path /proc reported for it when it was found.
type leftoverBackend struct {
	pid        int
	executable string
}

// findLeftoverBackends lists the processes under procDir whose executable is
// in binaryDir and whose parent is not self. Every backend binary lives in
// binaryDir, so only backends match; excluding self's children keeps the
// processes this server launched. A binary the builder has since replaced
// reads as "<path> (deleted)", which still carries the directory prefix.
func findLeftoverBackends(procDir, binaryDir string, self int) []leftoverBackend {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil
	}
	prefix := filepath.Clean(binaryDir) + string(filepath.Separator)
	var leftovers []leftoverBackend
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid == self {
			continue
		}
		executable, err := os.Readlink(filepath.Join(procDir, entry.Name(), "exe"))
		if err != nil || !strings.HasPrefix(executable, prefix) {
			continue
		}
		parent, state, ok := processStatus(procDir, pid)
		if !ok || parent == self || exited(state) {
			continue
		}
		leftovers = append(leftovers, leftoverBackend{pid: pid, executable: executable})
	}
	return leftovers
}

// stopLeftoverBackends asks each leftover to exit with SIGTERM, waits up to
// grace for them, then kills any that are still running the same executable.
// Re-reading the executable before SIGKILL keeps a reused pid safe.
func stopLeftoverBackends(procDir string, leftovers []leftoverBackend, grace time.Duration) {
	if len(leftovers) == 0 {
		return
	}
	for _, leftover := range leftovers {
		_ = syscall.Kill(leftover.pid, syscall.SIGTERM)
	}
	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) && anyRunning(procDir, leftovers) {
		time.Sleep(50 * time.Millisecond)
	}
	for _, leftover := range leftovers {
		if !leftoverRunning(procDir, leftover) {
			continue
		}
		_ = syscall.Kill(leftover.pid, syscall.SIGKILL)
	}
}

// anyRunning reports whether any leftover is still running.
func anyRunning(procDir string, leftovers []leftoverBackend) bool {
	for _, leftover := range leftovers {
		if leftoverRunning(procDir, leftover) {
			return true
		}
	}
	return false
}

// leftoverRunning reports whether leftover's pid still runs the executable it
// was found running, and has not exited.
func leftoverRunning(procDir string, leftover leftoverBackend) bool {
	executable, err := os.Readlink(filepath.Join(procDir, strconv.Itoa(leftover.pid), "exe"))
	if err != nil || executable != leftover.executable {
		return false
	}
	_, state, ok := processStatus(procDir, leftover.pid)
	return ok && !exited(state)
}

// processStatus reads a process's parent pid and state from procDir/<pid>/stat.
// The command name before them is parenthesised and may itself hold spaces or
// parentheses, so the fields are read after its last ')'.
func processStatus(procDir string, pid int) (parent int, state byte, ok bool) {
	stat, err := os.ReadFile(filepath.Join(procDir, strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, 0, false
	}
	end := bytes.LastIndexByte(stat, ')')
	if end < 0 {
		return 0, 0, false
	}
	fields := strings.Fields(string(stat[end+1:]))
	if len(fields) < 2 || len(fields[0]) != 1 {
		return 0, 0, false
	}
	parent, err = strconv.Atoi(fields[1])
	if err != nil {
		return 0, 0, false
	}
	return parent, fields[0][0], true
}

// exited reports whether a /proc state means the process has exited and only
// waits to be reaped: zombie or dead.
func exited(state byte) bool {
	return state == 'Z' || state == 'X'
}
