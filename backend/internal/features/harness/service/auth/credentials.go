package auth

import "github.com/futrx-com/remote.futrx.com/internal/features/harness/storage"

// Credentials keeps each provider's API key and saved accounts. The API key
// services and the account vault share one.
type Credentials interface {
	APIKeyStore
	AccountStore
}

var _ Credentials = (*storage.Store)(nil)

// OpenCredentials returns the provider API keys and saved accounts kept in
// dataDir. Nothing is read until they are asked for.
func OpenCredentials(dataDir string) Credentials {
	return storage.New(dataDir)
}
