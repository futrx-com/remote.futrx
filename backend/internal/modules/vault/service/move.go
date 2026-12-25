package service

import (
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// knownService is a service whose own tools read the address to use from a
// variable. A secret for it can be moved without changing what uses it.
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

// move is one secret to move, with the value it has now.
type move struct {
	secret vault.Secret
	value  string
}

// knownServices lists the services whose secrets move by themselves. Add one
// only after running its tools against a gateway address: many drop the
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

// planMoves picks the readable secrets of a project that can be moved without
// breaking what uses them. The rest stay readable: without a known site a
// secret would be of no use in the vault. setup is the project's setup script.
func planMoves(readable []project.Secret, setup string) []move {
	values := map[string]string{}
	for _, secret := range readable {
		values[secret.Key] = secret.Value
	}
	var moves []move
	for _, known := range knownServices() {
		// The script would send the placeholder to the service itself.
		if _, taken := values[known.addressVariable]; taken || strings.Contains(setup, known.host) {
			continue
		}
		// Its tools can use one address, so only one secret moves.
		index := slices.IndexFunc(known.keys, func(key string) bool {
			value, exists := values[key]
			return exists && validValue(value) && (known.length == 0 || len(value) == known.length)
		})
		if index < 0 {
			continue
		}
		secret := vault.Secret{
			Key: known.keys[index], BaseURL: known.baseURL, Auth: vault.Auth{Type: vault.AuthBearer},
			// What the secret could be used for until now, by whom it could.
			Rules: []string{vault.MethodAny + " /**"}, AddressVariable: known.addressVariable, OutsideRuns: true,
		}
		moves = append(moves, move{secret: secret, value: values[secret.Key]})
	}
	return moves
}

// conflicts reports whether the project's current protected secrets leave no
// room for the moved one.
func (m move) conflicts(current map[string]vault.Secret) bool {
	existing, exists := current[m.secret.Key]
	if exists {
		// Only an earlier attempt that was interrupted may be repeated.
		return existing.UpdatedBy != "" || !existing.SameDestination(m.secret) || existing.AddressVariable != m.secret.AddressVariable
	}
	for _, other := range current {
		if other.SharesVariable(m.secret) {
			return true
		}
	}
	return len(current) >= vault.MaxPerProject
}
