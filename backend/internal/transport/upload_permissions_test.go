package transport

import (
	"context"
	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type uploadIdentities struct{ authservice.UserDirectory }

func (uploadIdentities) IsAdmin(context.Context, string) (bool, error)      { return true, nil }
func (uploadIdentities) IsRegistered(context.Context, string) (bool, error) { return true, nil }

type uploadChats struct{}

func (uploadChats) Get(context.Context, servicechat.ID) (servicechat.Meta, error) {
	return servicechat.Meta{ProjectID: "beef"}, nil
}

type uploadPolicy struct {
	denied bool
	check  rbac.Check
}

func (p *uploadPolicy) Require(ctx context.Context, c rbac.Check) error {
	p.check = c
	if _, ok := rbac.ActorFromContext(ctx); !ok {
		return rbac.ErrActorRequired
	}
	if p.denied {
		return rbac.ErrDenied
	}
	return nil
}

func TestUploadRequiresFileCapabilityEvenForAuthenticatedAdministrator(t *testing.T) {
	dir := t.TempDir()
	factors, err := authstorage.NewTwoFactorStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authstorage.NewSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := authservice.New(context.Background(), authstorage.New(dir), uploadIdentities{}, func(string, string, string) authservice.OAuthProvider { return nil }, "https://remote.test", []byte("upload-permission-test-key"), factors, sessions, authservice.Options{PendingLoginTTL: time.Minute, EnrollmentTTL: time.Minute, RecoveryCodeCount: 5, SessionHistoryLimit: 10, SetupTokenTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.IssueSession(context.Background(), authservice.User{Email: "admin@example.com"}, authfeature.SignInMethodPassword, "", "")
	if err != nil {
		t.Fatal(err)
	}
	policy := &uploadPolicy{denied: true}
	gate := newAccessGate(auth, nil, uploadChats{})
	gate.workspaceAccess = workspaceaccessservice.New(policy)
	ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("admin@example.com"))
	req := httptest.NewRequest("POST", "https://remote.test/api/uploads", nil).WithContext(ctx)
	req.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: token})
	allowed, err := gate.CanUploadToChat(ctx, req, "abcd")
	if err != nil || allowed {
		t.Fatalf("denied upload: %v %v", allowed, err)
	}
	if policy.check.Permission != "workspace.files.use" || policy.check.Scope != rbac.ProjectScope("beef") {
		t.Fatal(policy.check)
	}
	policy.denied = false
	if allowed, err = gate.CanUploadToChat(ctx, req, "abcd"); err != nil || !allowed {
		t.Fatalf("allowed upload: %v %v", allowed, err)
	}
}
