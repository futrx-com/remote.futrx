// Package extensions decides who may change what is installed in a CLI home,
// and makes those changes through the harness's adapter. It is the platform
// side of the adapter's Extensions section and ExtensionManager: the adapter
// says which kinds it manages and how, and this package checks the kind and
// the caller first.
package extensions

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// Service lists and changes a login's extensions through its harness's
// adapter. Listing needs only a harness that manages extensions; installing,
// removing, and turning one on or off also need the Authorizer's consent.
type Service struct {
	authorizer Authorizer
}

// Authorizer decides whether the caller in ctx may change the extensions of
// login for harness.
type Authorizer interface {
	AuthorizeExtensionChange(ctx context.Context, harness adapter.Manifest, login adapter.Login) error
}

// New returns a Service that asks authorizer before every change.
func New(authorizer Authorizer) *Service {
	return &Service{authorizer: authorizer}
}

// List returns the extensions installed in login's CLI home, of the kinds
// the harness manages. It returns ErrUnsupported when it manages none.
func (s *Service) List(ctx context.Context, harness adapter.RemoteHarnessAdapter, login adapter.Login) ([]adapter.Extension, error) {
	manager, manifest, err := managerFor(harness)
	if err != nil {
		return nil, err
	}
	extensions, err := manager.ListExtensions(ctx, login)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(extensions, func(extension adapter.Extension) bool {
		return !slices.Contains(manifest.Extensions.Kinds, extension.Kind)
	}), nil
}

// Install installs an extension of kind from source into login's CLI home.
func (s *Service) Install(ctx context.Context, harness adapter.RemoteHarnessAdapter, login adapter.Login, kind adapter.ExtensionKind, source string) (adapter.Extension, error) {
	manager, err := s.change(ctx, harness, login, kind, source)
	if err != nil {
		return adapter.Extension{}, err
	}
	return manager.InstallExtension(ctx, login, kind, source)
}

// Remove uninstalls the extension id of kind from login's CLI home.
func (s *Service) Remove(ctx context.Context, harness adapter.RemoteHarnessAdapter, login adapter.Login, kind adapter.ExtensionKind, id string) error {
	manager, err := s.change(ctx, harness, login, kind, id)
	if err != nil {
		return err
	}
	return manager.RemoveExtension(ctx, login, kind, id)
}

// SetEnabled turns the extension id of kind on or off in login's CLI home.
func (s *Service) SetEnabled(ctx context.Context, harness adapter.RemoteHarnessAdapter, login adapter.Login, kind adapter.ExtensionKind, id string, enabled bool) error {
	manager, err := s.change(ctx, harness, login, kind, id)
	if err != nil {
		return err
	}
	return manager.SetExtensionEnabled(ctx, login, kind, id, enabled)
}

// change checks a change of kind naming reference and returns the manager
// to make it with: the harness must manage kind, reference must be one
// non-empty line, and the Authorizer must consent.
func (s *Service) change(ctx context.Context, harness adapter.RemoteHarnessAdapter, login adapter.Login, kind adapter.ExtensionKind, reference string) (adapter.ExtensionManager, error) {
	manager, manifest, err := managerFor(harness)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(manifest.Extensions.Kinds, kind) {
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, kind)
	}
	if strings.TrimSpace(reference) == "" || strings.ContainsAny(reference, "\r\n\x00") {
		return nil, fmt.Errorf("%w: %q", ErrInvalidReference, reference)
	}
	if err := s.authorizer.AuthorizeExtensionChange(ctx, manifest, login); err != nil {
		return nil, err
	}
	return manager, nil
}

// managerFor returns harness's ExtensionManager and manifest, or
// ErrUnsupported when the harness manages no extensions.
func managerFor(harness adapter.RemoteHarnessAdapter) (adapter.ExtensionManager, adapter.Manifest, error) {
	manifest := harness.Manifest()
	manager, ok := harness.(adapter.ExtensionManager)
	if !ok || len(manifest.Extensions.Kinds) == 0 {
		return nil, manifest, fmt.Errorf("%w: %s", ErrUnsupported, manifest.ID)
	}
	return manager, manifest, nil
}
