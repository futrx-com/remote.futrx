package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// protectedNames protects the names it holds.
type protectedNames struct {
	names   map[string]bool
	deleted project.ID
	err     error
}

func (p *protectedNames) Protects(_ context.Context, _ project.ID, key string) (bool, error) {
	return p.names[key], p.err
}

func (p *protectedNames) DeleteProject(_ context.Context, id project.ID) error {
	p.deleted = id
	return errors.New("logged, and the project is still deleted")
}

func TestAPlainSecretCannotTakeTheNameOfAProtectedOne(t *testing.T) {
	ctx := context.Background()
	repository := &deleteTestRepository{meta: project.Meta{ID: "deadbeef"}}
	svc := service.New(repository, service.ContainerDependencies{}, newSecretStore(t, t.TempDir()), nil, service.WithAuthorizer(allowAllAuthorizer{}))
	protected := &protectedNames{names: map[string]bool{"TOKEN": true}}
	svc.SetProtectedSecrets(protected)

	if _, err := svc.SetSecret(ctx, "deadbeef", "TOKEN", "readable"); !errors.Is(err, project.ErrSecretProtected) {
		t.Fatalf("SetSecret = %v, want ErrSecretProtected", err)
	}
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "readable"); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]bool{"TOKEN": false, "OTHER": true} {
		if got, err := svc.HasSecret(ctx, "deadbeef", key); err != nil || got != want {
			t.Errorf("HasSecret(%s) = %v, %v", key, got, err)
		}
	}
	protected.err = errors.New("disk error")
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "changed"); !errors.Is(err, protected.err) {
		t.Fatalf("SetSecret without an answer = %v", err)
	}
	if err := svc.Delete(ctx, "deadbeef"); err != nil || protected.deleted != "deadbeef" || !repository.deleted {
		t.Fatalf("delete = %v, protected secrets of %q", err, protected.deleted)
	}
}
