package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// revealedSecret is a secret with its value.
type revealedSecret struct {
	vault.Secret
	value string
}

// reveal returns the secret whose address was called, followed by the others
// at the same host: what the host was sent through one address may come back
// through another one. The substitution puts in the values that may go to path
// below that address, and refuses the project's other ones.
func reveal(ctx context.Context, repo Repository, call *call, path string) ([]revealedSecret, substitution, error) {
	fill := substitution{standIns: map[string]standIn{}, used: &call.used}
	listed, err := repo.List(ctx, call.projectID)
	if err != nil {
		return nil, fill, err
	}
	called := slices.IndexFunc(listed, func(secret vault.Secret) bool { return secret.Key == call.key })
	if called < 0 || listed[called].Protocol != "" {
		return nil, fill, vault.ErrNotFound
	}
	read := []vault.Secret{listed[called]}
	for _, secret := range listed {
		if secret.Protocol != "" {
			continue
		}
		fill.standIns[secret.AddressVariable] = standIn{key: secret.Key, refused: fmt.Errorf(
			"%s: %w, %s; send the requests that need it to $%s", secret.Key, vault.ErrOtherSite, secret.BaseURL, secret.AddressVariable)}
		if secret.Key != call.key && secret.SharesHost(listed[called]) {
			read = append(read, secret)
		}
	}
	revealed := make([]revealedSecret, 0, len(read))
	for i, listed := range read {
		secret, value, err := repo.Reveal(ctx, call.projectID, listed.Key)
		switch {
		case err != nil && i == 0:
			return nil, fill, err
		case errors.Is(err, vault.ErrNotFound):
			delete(fill.standIns, listed.AddressVariable)
			continue
		case err != nil:
			fill.standIns[listed.AddressVariable] = standIn{key: listed.Key, refused: fmt.Errorf("%s: %w", listed.Key, err)}
			continue
		}
		if secret.Protocol != "" {
			return nil, fill, vault.ErrChanged
		}
		revealed = append(revealed, revealedSecret{secret, value})
		// Whether it may go there depends on the site it was read with.
		if secret.Covers(revealed[0].BaseURL + path) {
			fill.standIns[secret.AddressVariable] = standIn{key: secret.Key, value: value}
		}
	}
	return revealed, fill, nil
}
