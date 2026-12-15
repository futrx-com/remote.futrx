// Package lxd installs and initializes LXD on the host while preserving
// Remote's unprivileged workspace-container boundary.
package lxd

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// UnprivilegedLXCHost reports whether this host is itself an unprivileged LXC
// container. In an unprivileged outer LXC, container UID 0 maps to a non-zero
// UID on the Proxmox host; a privileged outer container maps 0 to 0.
func UnprivilegedLXCHost(ctx context.Context, r host.Runner, uidMapPath string) bool {
	virt, _ := r.Output(ctx, host.Cmd("systemd-detect-virt", "--container"))
	if strings.TrimSpace(virt) != "lxc" {
		return false
	}
	rows, err := readIDMap(uidMapPath)
	if err != nil {
		return false
	}
	found, unprivileged := false, false
	for _, row := range rows {
		if row[0] == 0 {
			found = true
			unprivileged = row[1] != 0
		}
	}
	return found && unprivileged
}

// NestedIDMapAvailable reports whether both the UID and GID maps delegate the
// size IDs starting at base, the range nested project containers map to.
func NestedIDMapAvailable(uidMap, gidMap string, base, size int) bool {
	return idRangeMapped(uidMap, base, size) && idRangeMapped(gidMap, base, size)
}

// idRangeMapped reports whether one line of a /proc ID map covers the whole
// wanted range.
func idRangeMapped(path string, start, count int) bool {
	rows, err := readIDMap(path)
	if err != nil {
		return false
	}
	for _, row := range rows {
		if row[0] <= int64(start) && row[0]+row[2] >= int64(start)+int64(count) {
			return true
		}
	}
	return false
}

// readIDMap parses a /proc/<pid>/{uid,gid}_map file into (inside, outside,
// count) rows. Missing or non-numeric fields read as 0, as awk does.
func readIDMap(path string) ([][3]int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var rows [][3]int64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var row [3]int64
		for i, value := range strings.Fields(scanner.Text()) {
			if i >= 3 {
				break
			}
			row[i], _ = strconv.ParseInt(value, 10, 64)
		}
		rows = append(rows, row)
	}
	return rows, scanner.Err()
}
