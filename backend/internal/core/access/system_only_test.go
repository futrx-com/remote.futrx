package access_test

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// A service with no policy authorizer fails closed: only trusted internal
// work passes, a signed-in user is denied, and a context with no actor is
// told an actor is required.
func TestSystemOnlyAuthorizerFailsClosed(t *testing.T) {
	check := access.Check{Permission: "workspace.ide.open", Scope: access.PlatformScope()}
	var authorizer access.SystemOnlyAuthorizer

	if err := authorizer.Require(context.Background(), check); !errors.Is(err, access.ErrActorRequired) {
		t.Errorf("no actor: err = %v, want ErrActorRequired", err)
	}
	user := access.ContextWithActor(context.Background(), access.UserActor("admin@example.com"))
	if err := authorizer.Require(user, check); !errors.Is(err, access.ErrDenied) {
		t.Errorf("signed-in user: err = %v, want ErrDenied", err)
	}
	if err := authorizer.Require(access.ContextWithSystemActor(context.Background()), check); err != nil {
		t.Errorf("system actor: err = %v, want nil", err)
	}
}
