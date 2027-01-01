package service

import "github.com/futrx-com/remote.futrx.com/internal/modules/vault"

// addressVariables prefers the endpoint variable read by the site's tools.
// A custom site, or a second key for the same site, uses the key's own URL.
func addressVariables(secret vault.Secret) []string {
	var endpoint string
	switch secret.BaseURL {
	case "https://api.hetzner.cloud/v1":
		endpoint = "HCLOUD_ENDPOINT"
	case "https://api.cloudflare.com/client/v4":
		endpoint = "CLOUDFLARE_API_BASE_URL"
	}
	fallback := secret.Key + vault.AddressSuffix
	if endpoint != "" && endpoint != secret.Key {
		return []string{endpoint, fallback}
	}
	return []string{fallback}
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
