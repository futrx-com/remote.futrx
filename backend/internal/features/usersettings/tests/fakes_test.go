package tests

import (
	"context"
	"errors"

	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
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
func (everyProvider) DefaultProvider(harnessmodule.ExecutionScope) harness.ProviderID {
	return ""
}

// signedInSessions treats any request carrying a session cookie as the user
// session, and rejects requests without one.
type signedInSessions struct {
	session serviceauth.Session
}

func (s signedInSessions) CurrentSession(_ context.Context, cookieValue string) (*serviceauth.Session, error) {
	if cookieValue == "" {
		return nil, errors.New("no session")
	}
	return &s.session, nil
}
