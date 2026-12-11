package service

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/previewaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
)

// previewHostPattern matches <slug>--<port>.dev.<base> preview hosts.
var previewHostPattern = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)--(\d{4,5})\.dev\.(.+)$`)

// parsePreviewHost resolves host to the project slug and port behind a
// <slug>--<port>.dev.<base> preview URL on the platform's base URL. Anything
// else yields an empty slug.
func parsePreviewHost(host, baseURL string) (string, int) {
	match := previewHostPattern.FindStringSubmatch(host)
	if match == nil {
		return "", 0
	}
	base := strings.ToLower(strings.TrimSpace(baseHost(baseURL)))
	if base == "" || match[3] != base {
		return "", 0
	}
	port, err := strconv.Atoi(match[2])
	if err != nil {
		return match[1], 0
	}
	return match[1], port
}

// baseHost returns the host name of base, or "" when it does not parse.
func baseHost(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// capabilityFor returns the workspace tool a preview port serves, or "" for
// a port that serves the project's own application.
func capabilityFor(port int) string {
	switch port {
	case previewaccess.IDEPort:
		return workspaceaccess.IDE
	case previewaccess.TerminalPort:
		return workspaceaccess.Terminal
	case previewaccess.FilesPort:
		return workspaceaccess.Files
	case previewaccess.BrowserPort:
		return workspaceaccess.Browser
	}
	return ""
}
