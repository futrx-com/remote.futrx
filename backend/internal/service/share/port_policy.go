package share

import configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"

// ShareablePort reports whether port may back a public preview link.
func ShareablePort(port int) error {
	if port < configconstants.ProjectPreviewMinPort || port > configconstants.ProjectPreviewMaxPort {
		return ErrInvalidPort
	}

	// Chromium's DevTools listener is platform plumbing, not a user
	// application. Public access to it would bypass its intended edge
	// authorization boundary.
	switch port {
	case configconstants.ProjectPreviewBrowserDevToolsPort:
		return ErrPortNotShareable
	default:
		return nil
	}
}
