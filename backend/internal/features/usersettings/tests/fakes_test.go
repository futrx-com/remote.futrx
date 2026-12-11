package tests

import (
	"context"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
)

// memoryRepo keeps one user's settings in memory, so tests exercise the real
// service without touching disk.
type memoryRepo struct {
	settings service.Settings
	exists   bool
	saved    bool
}

func (r *memoryRepo) Get(context.Context, service.Key) (service.Settings, error) {
	if !r.exists {
		return service.Settings{}, usersettings.ErrNotFound
	}
	return r.settings, nil
}

func (r *memoryRepo) Save(_ context.Context, _ service.Key, settings service.Settings) (service.Settings, error) {
	r.settings = settings
	r.exists = true
	r.saved = true
	return settings, nil
}

// everyProvider is a provider catalog where every valid provider is installed
// and runs in every scope, with no preferred default.
type everyProvider struct{}

func (everyProvider) HasProvider(string) bool                                 { return true }
func (everyProvider) SupportsScope(string, harnessmodule.ExecutionScope) bool { return true }
func (everyProvider) DefaultProvider(harnessmodule.ExecutionScope) harnessservice.ProviderID {
	return ""
}
