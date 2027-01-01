package storage

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// privateLayout infers the executable layout from extracted files. The catalog loader checks
// every ELF against this machine before the directory can be published.
func privateLayout(dir string, size int64) (applications.BinaryRelease, error) {
	r := applications.BinaryRelease{Target: runtime.GOOS + "/" + runtime.GOARCH, Size: size}
	entries, err := os.ReadDir(filepath.Join(dir, "bin"))
	if err != nil {
		return r, fmt.Errorf("private applications require compiled binaries")
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "host":
			r.Host = true
		case path.Base(applications.FutrxAppBinary):
			r.FutrxApp = true
		case "container":
			commands, err := os.ReadDir(filepath.Join(dir, "bin", "container"))
			if err != nil {
				return r, err
			}
			for _, cmd := range commands {
				r.Commands = append(r.Commands, cmd.Name())
			}
		default:
			return r, fmt.Errorf("unexpected executable %s", entry.Name())
		}
	}
	return r, nil
}

// Private releases use the SDK's numeric versions. Marketplace versions use
// their signed predecessor list instead.
func privateVersion(label string) []uint64 {
	parts := strings.Split(label, ".")
	if len(parts) != 3 {
		return nil
	}
	var result []uint64
	for _, p := range parts {
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != p {
			return nil
		}
		result = append(result, n)
	}
	return result
}
