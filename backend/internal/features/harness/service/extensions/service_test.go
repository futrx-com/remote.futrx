package extensions

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// errDenied is the fake authorizer's refusal.
var errDenied = errors.New("not allowed")

// pluginHarness manages plugins and records the calls it gets.
type pluginHarness struct {
	calls     *[]string
	installed []adapter.Extension
}

// noExtensions manages no extensions.
type noExtensions struct{ pluginHarness }

// authorizer allows or refuses every change.
type authorizer struct{ allow bool }

// Manifest declares plugins.
func (h pluginHarness) Manifest() adapter.Manifest {
	return adapter.Manifest{ID: "acme", Extensions: adapter.ExtensionSupport{Kinds: []adapter.ExtensionKind{adapter.ExtensionPlugin}}}
}

// Launch is not used.
func (pluginHarness) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{}, nil
}

// NewProtocol is not used.
func (pluginHarness) NewProtocol(adapter.Run) adapter.Protocol { return nil }

// ClassifyFailure is not used.
func (pluginHarness) ClassifyFailure(adapter.Failure) error { return nil }

// Capabilities is not used.
func (pluginHarness) Capabilities(context.Context, adapter.Login) (service.Capabilities, error) {
	return service.Capabilities{}, nil
}

// ListExtensions returns the installed extensions.
func (h pluginHarness) ListExtensions(context.Context, adapter.Login) ([]adapter.Extension, error) {
	return h.installed, nil
}

// InstallExtension records the install.
func (h pluginHarness) InstallExtension(_ context.Context, _ adapter.Login, kind adapter.ExtensionKind, source string) (adapter.Extension, error) {
	*h.calls = append(*h.calls, "install "+source)
	return adapter.Extension{Kind: kind, ID: source}, nil
}

// RemoveExtension records the removal.
func (h pluginHarness) RemoveExtension(_ context.Context, _ adapter.Login, _ adapter.ExtensionKind, id string) error {
	*h.calls = append(*h.calls, "remove "+id)
	return nil
}

// SetExtensionEnabled records the change.
func (h pluginHarness) SetExtensionEnabled(_ context.Context, _ adapter.Login, _ adapter.ExtensionKind, id string, enabled bool) error {
	state := "disable "
	if enabled {
		state = "enable "
	}
	*h.calls = append(*h.calls, state+id)
	return nil
}

// Manifest declares no extensions.
func (noExtensions) Manifest() adapter.Manifest {
	return adapter.Manifest{ID: "plain"}
}

// AuthorizeExtensionChange allows or refuses.
func (a authorizer) AuthorizeExtensionChange(context.Context, adapter.Manifest, adapter.Login) error {
	if !a.allow {
		return errDenied
	}
	return nil
}

// TestServiceChangesOnlyWhatIsAllowed checks listing, the kind and
// reference checks, and that the authorizer is asked before each change.
func TestServiceChangesOnlyWhatIsAllowed(t *testing.T) {
	var calls []string
	harness := pluginHarness{calls: &calls, installed: []adapter.Extension{
		{Kind: adapter.ExtensionPlugin, ID: "review"},
		{Kind: adapter.ExtensionMCPServer, ID: "github"},
	}}
	ctx, login := context.Background(), adapter.Login{Method: "subscription"}
	allowed := New(authorizer{allow: true})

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
	if _, err := allowed.Install(ctx, harness, login, adapter.ExtensionMCPServer, "github"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Install(mcp-server) = %v, want ErrUnsupported", err)
	}
	if err := allowed.Remove(ctx, harness, login, adapter.ExtensionPlugin, "a\nb"); !errors.Is(err, ErrInvalidReference) {
		t.Errorf("Remove(two lines) = %v, want ErrInvalidReference", err)
	}
	if err := New(authorizer{}).Remove(ctx, harness, login, adapter.ExtensionPlugin, "review"); !errors.Is(err, errDenied) {
		t.Errorf("Remove() unauthorized = %v, want the authorizer's refusal", err)
	}
	if _, err := allowed.List(ctx, noExtensions{harness}, login); !errors.Is(err, ErrUnsupported) {
		t.Errorf("List() on a harness without extensions = %v, want ErrUnsupported", err)
	}
	if len(calls) != 0 {
		t.Fatalf("refused changes reached the adapter: %q", calls)
	}
}
