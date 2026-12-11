package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/extensions"
)

// extensionsErrDenied is the fake authorizer's refusal.
var extensionsErrDenied = errors.New("not allowed")

// extensionsPluginHarness manages plugins and records the calls it gets.
type extensionsPluginHarness struct {
	calls     *[]string
	installed []adapter.Extension
}

// extensionsNoExtensions manages no extensions.
type extensionsNoExtensions struct{ extensionsPluginHarness }

// extensionsAuthorizer allows or refuses every change.
type extensionsAuthorizer struct{ allow bool }

// Manifest declares plugins.
func (h extensionsPluginHarness) Manifest() adapter.Manifest {
	return adapter.Manifest{ID: "acme", Extensions: adapter.ExtensionSupport{Kinds: []adapter.ExtensionKind{adapter.ExtensionPlugin}}}
}

// Launch is not used.
func (extensionsPluginHarness) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{}, nil
}

// NewProtocol is not used.
func (extensionsPluginHarness) NewProtocol(adapter.Run) adapter.Protocol { return nil }

// ClassifyFailure is not used.
func (extensionsPluginHarness) ClassifyFailure(adapter.Failure) error { return nil }

// Capabilities is not used.
func (extensionsPluginHarness) Capabilities(context.Context, adapter.Login) (service.Capabilities, error) {
	return service.Capabilities{}, nil
}

// ListExtensions returns the installed extensions.
func (h extensionsPluginHarness) ListExtensions(context.Context, adapter.Login) ([]adapter.Extension, error) {
	return h.installed, nil
}

// InstallExtension records the install.
func (h extensionsPluginHarness) InstallExtension(_ context.Context, _ adapter.Login, kind adapter.ExtensionKind, source string) (adapter.Extension, error) {
	*h.calls = append(*h.calls, "install "+source)
	return adapter.Extension{Kind: kind, ID: source}, nil
}

// RemoveExtension records the removal.
func (h extensionsPluginHarness) RemoveExtension(_ context.Context, _ adapter.Login, _ adapter.ExtensionKind, id string) error {
	*h.calls = append(*h.calls, "remove "+id)
	return nil
}

// SetExtensionEnabled records the change.
func (h extensionsPluginHarness) SetExtensionEnabled(_ context.Context, _ adapter.Login, _ adapter.ExtensionKind, id string, enabled bool) error {
	state := "disable "
	if enabled {
		state = "enable "
	}
	*h.calls = append(*h.calls, state+id)
	return nil
}

// Manifest declares no extensions.
func (extensionsNoExtensions) Manifest() adapter.Manifest {
	return adapter.Manifest{ID: "plain"}
}

// AuthorizeExtensionChange allows or refuses.
func (a extensionsAuthorizer) AuthorizeExtensionChange(context.Context, adapter.Manifest, adapter.Login) error {
	if !a.allow {
		return extensionsErrDenied
	}
	return nil
}

// TestExtensionsServiceChangesOnlyWhatIsAllowed checks listing, the kind and
// reference checks, and that the authorizer is asked before each change.
func TestExtensionsServiceChangesOnlyWhatIsAllowed(t *testing.T) {
	var calls []string
	harness := extensionsPluginHarness{calls: &calls, installed: []adapter.Extension{
		{Kind: adapter.ExtensionPlugin, ID: "review"},
		{Kind: adapter.ExtensionMCPServer, ID: "github"},
	}}
	ctx, login := context.Background(), adapter.Login{Method: "subscription"}
	allowed := extensions.New(extensionsAuthorizer{allow: true})

	listed, err := allowed.List(ctx, harness, login)
	if err != nil || len(listed) != 1 || listed[0].ID != "review" {
		t.Fatalf("List() = %+v, %v; want only the plugin kind the harness manages", listed, err)
	}
	if _, err := allowed.Install(ctx, harness, login, adapter.ExtensionPlugin, "lint@acme"); err != nil {
		t.Fatalf("Install() = %v", err)
	}
	if err := allowed.SetEnabled(ctx, harness, login, adapter.ExtensionPlugin, "review", false); err != nil {
		t.Fatalf("SetEnabled() = %v", err)
	}
	if err := allowed.Remove(ctx, harness, login, adapter.ExtensionPlugin, "review"); err != nil {
		t.Fatalf("Remove() = %v", err)
	}
	if want := []string{"install lint@acme", "disable review", "remove review"}; !slices.Equal(calls, want) {
		t.Fatalf("calls = %q, want %q", calls, want)
	}

	calls = nil
	if _, err := allowed.Install(ctx, harness, login, adapter.ExtensionMCPServer, "github"); !errors.Is(err, extensions.ErrUnsupported) {
		t.Errorf("Install(mcp-server) = %v, want ErrUnsupported", err)
	}
	if err := allowed.Remove(ctx, harness, login, adapter.ExtensionPlugin, "a\nb"); !errors.Is(err, extensions.ErrInvalidReference) {
		t.Errorf("Remove(two lines) = %v, want ErrInvalidReference", err)
	}
	if err := extensions.New(extensionsAuthorizer{}).Remove(ctx, harness, login, adapter.ExtensionPlugin, "review"); !errors.Is(err, extensionsErrDenied) {
		t.Errorf("Remove() unauthorized = %v, want the authorizer's refusal", err)
	}
	if _, err := allowed.List(ctx, extensionsNoExtensions{harness}, login); !errors.Is(err, extensions.ErrUnsupported) {
		t.Errorf("List() on a harness without extensions = %v, want ErrUnsupported", err)
	}
	if len(calls) != 0 {
		t.Fatalf("refused changes reached the adapter: %q", calls)
	}
}
