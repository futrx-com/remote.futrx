package installation

import (
	"bufio"
	"os"
	"strings"
)

// baseURLPrefix starts the line the installer renders into the backend's
// unit, Environment=BASE_URL=https://<hostname>.
const baseURLPrefix = "Environment=BASE_URL=https://"

// HostnameFromUnits returns the hostname in the first readable unit file
// among paths that sets BASE_URL. Pass the canonical unit before the legacy
// one: during a rename migration only the legacy unit may exist yet.
func HostnameFromUnits(paths ...string) (string, bool) {
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			if hostname, ok := strings.CutPrefix(scanner.Text(), baseURLPrefix); ok && hostname != "" {
				file.Close()
				return hostname, true
			}
		}
		file.Close()
	}
	return "", false
}
