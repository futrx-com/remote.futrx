package service

import "github.com/futrx-com/remote.futrx.com/internal/modules/vault"

// knownService is a service whose own tools read the address to use from a
// variable. A secret for it works, and can be moved, without changing what uses
// it.
type knownService struct {
	// keys are the usual names of its secret, the one its tools read first.
	keys    []string
	baseURL string
	// addressVariable is what its tools read the address from.
	addressVariable string
	// host is what a script that calls the service directly mentions.
	host string
	// length is the length of its secret, or 0 when it varies. It tells the
	// secret from one for another service of the same company.
	length int
}

// knownServices lists these services. Their secrets move by themselves, so add
// one only after running its tools against a gateway address: many drop the
// address's path, and some read a different variable in each language.
func knownServices() []knownService {
	return []knownService{
		{
			keys:    []string{"HCLOUD_TOKEN", "HETZNER_API_TOKEN", "HETZNER_CLOUD_TOKEN", "HETZNER_TOKEN", "HCLOUD_API_TOKEN"},
			baseURL: "https://api.hetzner.cloud/v1", addressVariable: "HCLOUD_ENDPOINT", host: "api.hetzner.cloud", length: 64,
		},
		{
			keys:    []string{"CLOUDFLARE_API_TOKEN", "CF_API_TOKEN"},
			baseURL: "https://api.cloudflare.com/client/v4", addressVariable: "CLOUDFLARE_API_BASE_URL", host: "api.cloudflare.com",
		},
	}
}

// addressVariables returns the names a secret's address variable may have, the
// best first: the one the site's own tools read, and the secret's own name with
// a suffix.
func addressVariables(secret vault.Secret) []string {
	var names []string
	for _, known := range knownServices() {
		if known.baseURL == secret.BaseURL && known.addressVariable != secret.Key {
			names = append(names, known.addressVariable)
		}
	}
	return append(names, secret.Key+vault.AddressSuffix)
}

// freeVariable returns the first of names that secret can have as its address
// variable beside the project's current secrets, or an empty string.
func freeVariable(secret vault.Secret, names []string, current map[string]vault.Secret) string {
	for _, name := range names {
		secret.AddressVariable = name
		free := true
		for _, other := range current {
			free = free && (other.Key == secret.Key || !other.SharesVariable(secret))
		}
		if free {
			return name
		}
	}
	return ""
}
