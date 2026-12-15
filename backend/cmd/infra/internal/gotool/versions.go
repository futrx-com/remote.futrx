package gotool

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Versions are the KEY=VALUE pins of a checkout's version manifest,
// infra/versions.env. The shell sources the same file, so only plain
// assignments, comments and blank lines are expected.
type Versions struct {
	// path is the manifest the pins were read from, for error messages.
	path string
	// values holds each pin by key.
	values map[string]string
}

// manifestPath is the version manifest relative to a checkout. It is a
// symlink to the manifest the backend embeds.
const manifestPath = "infra/versions.env"

// goVersionKey pins the exact Go release.
const goVersionKey = "GO_VERSION"

// ReadVersions parses the manifest at path.
func ReadVersions(path string) (Versions, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Versions{}, fmt.Errorf("missing version manifest: %s: %w", path, err)
	}
	versions := Versions{path: path, values: map[string]string{}}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		versions.values[strings.TrimSpace(key)] = unquote(strings.TrimSpace(value))
	}
	return versions, scanner.Err()
}

// CheckoutVersions parses the version manifest of the checkout at dir.
func CheckoutVersions(dir string) (Versions, error) {
	return ReadVersions(filepath.Join(dir, manifestPath))
}

// Get returns the pin for key and whether it is set.
func (v Versions) Get(key string) (string, bool) {
	value, ok := v.values[key]
	return value, ok && value != ""
}

// Go returns the pinned Go release, such as "1.25.13".
func (v Versions) Go() (string, error) {
	version, ok := v.Get(goVersionKey)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrMissingVersion, v.path)
	}
	return version, nil
}

// unquote removes one pair of matching single or double quotes.
func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}
