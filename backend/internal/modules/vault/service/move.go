package service

import (
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// move is one secret to move, with the value it has now.
type move struct {
	secret vault.Secret
	value  string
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
			Key: known.keys[index], BaseURL: known.baseURL, AddressVariable: known.addressVariable,
			// Whatever could use the secret until now still can.
			OutsideRuns: true,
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
