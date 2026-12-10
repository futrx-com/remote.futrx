package codex

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// validateSubscriptionCredentials returns ErrCodexAPIKeyAuth when the
// profile's host auth.json is an API-key login. Project preparation calls it
// before copying credentials into a container.
func validateSubscriptionCredentials(profile provisioning.Profile) error {
	if codexAuthUsesAPIKey(profile.Credentials.Files[0].HostPath) {
		return ErrCodexAPIKeyAuth
	}
	return nil
}

// codexAuthUsesAPIKey reports whether the auth.json at path is an API-key
// login.
func codexAuthUsesAPIKey(path string) bool {
	_, usesAPIKey := codexAuthMode(path)
	return usesAPIKey
}
