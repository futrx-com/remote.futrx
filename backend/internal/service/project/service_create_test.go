package project

import (
	"context"
	"errors"
	"fmt"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/version"
)

func TestCreateRefusesBeforeRecordingWhenTheHostIsFull(t *testing.T) {
	full := fmt.Errorf("%w: 1.0 GiB free", ErrInsufficientStorage)
	repo := &startTestRepository{}
	lifecycle := &startTestLifecycle{state: ContainerStateMissing, capacityErr: full}
	service := New(repo, ContainerDependencies{Lifecycle: lifecycle}, nil, nil)

	_, err := service.Create(rbac.ContextWithSystemActor(context.Background()), CreateInput{Name: "demo"}, "owner@example.com")
	if !errors.Is(err, ErrInsufficientStorage) {
		t.Fatalf("Create() error = %v, want ErrInsufficientStorage", err)
	}
	if repo.meta.Name != "" {
		t.Fatalf("repository meta = %#v, want nothing recorded", repo.meta)
	}
	if lifecycle.launchCalls != 0 {
		t.Fatalf("Ensure calls = %d, want none", lifecycle.launchCalls)
	}
}

func TestCreateValidatesTheNameBeforeCheckingCapacity(t *testing.T) {
	lifecycle := &startTestLifecycle{capacityErr: ErrInsufficientStorage}
	service := New(&startTestRepository{}, ContainerDependencies{Lifecycle: lifecycle}, nil, nil)

	if _, err := service.Create(rbac.ContextWithSystemActor(context.Background()), CreateInput{Name: "  "}, ""); !errors.Is(err, ErrNameRequired) {
		t.Fatalf("Create() error = %v, want ErrNameRequired", err)
	}
}

func TestProjectNameRejectsReservedSeparator(t *testing.T) {
	for _, name := range []string{"game--head", "--start", "end--", "a---b"} {
		repo := &startTestRepository{meta: Meta{ID: "abcd", Name: "original"}}
		lifecycle := &startTestLifecycle{capacityErr: ErrInsufficientStorage}
		service := New(repo, ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
		if _, err := service.Create(rbac.ContextWithSystemActor(context.Background()), CreateInput{Name: name}, ""); !errors.Is(err, ErrReservedNameSeparator) {
			t.Fatalf("Create(%q): %v", name, err)
		}
		if _, err := service.Update(rbac.ContextWithSystemActor(context.Background()), "abcd", UpdateInput{Name: &name}); !errors.Is(err, ErrReservedNameSeparator) {
			t.Fatalf("Update(%q): %v", name, err)
		}
		if repo.meta.Name != "original" || lifecycle.launchCalls != 0 {
			t.Fatal("invalid name caused a mutation")
		}
	}
}

func TestCreateRecordsWorkspaceMigrationBaseline(t *testing.T) {
	original := version.Version
	t.Cleanup(func() { version.Version = original })
	for _, tc := range []struct{ build, want string }{
		{"v0.40.0", "0.40.0"},
		{"qa-0.39.0-abcdef", ""},
	} {
		version.Version = tc.build
		repo := &startTestRepository{}
		service := New(repo, ContainerDependencies{}, nil, nil)
		meta, err := service.Create(rbac.ContextWithSystemActor(context.Background()), CreateInput{Name: "demo"}, "")
		if err != nil || meta.CreatedRelease != tc.want {
			t.Fatalf("build %s: createdRelease=%q err=%v", tc.build, meta.CreatedRelease, err)
		}
	}
}
