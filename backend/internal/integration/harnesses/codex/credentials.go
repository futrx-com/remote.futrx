package codex

import (
	"errors"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

var ErrCodexAPIKeyAuth = errors.New("Codex is logged in with an API key; run codex login with ChatGPT to use subscription limits")

func validateSubscriptionCredentials(profile provisioning.Profile) error {
	if codexAuthUsesAPIKey(profile.Credentials.Files[0].HostPath) {
		return ErrCodexAPIKeyAuth
	}
	return nil
}

func codexAuthUsesAPIKey(path string) bool {
	_, usesAPIKey := codexAuthMode(path)
	return usesAPIKey
}
