package service

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/projectshare"
)

// ShareablePort reports whether port may back a public preview link.
func ShareablePort(port int) error {
	if port < project.PreviewMinPort || port > project.PreviewMaxPort {
		return projectshare.ErrInvalidPort
	}

	// Chromium's DevTools listener is platform plumbing, not a user
	// application. Public access to it would bypass its intended edge
	// authorization boundary.
	switch port {
	case projectshare.BrowserDevToolsPort:
		return projectshare.ErrPortNotShareable
	default:
		return nil
	}
}
