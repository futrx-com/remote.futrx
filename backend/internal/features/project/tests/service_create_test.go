package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/version"
)

func TestCreateRefusesBeforeRecordingWhenTheHostIsFull(t *testing.T) {
	full := fmt.Errorf("%w: 1.0 GiB free", project.ErrInsufficientStorage)
	repo := &startTestRepository{}
	lifecycle := &startTestLifecycle{state: project.ContainerStateMissing, capacityErr: full}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)

	_, err := svc.Create(coreaccess.ContextWithSystemActor(context.Background()), service.CreateInput{Name: "demo"}, "owner@example.com")
	if !errors.Is(err, project.ErrInsufficientStorage) {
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
	lifecycle := &startTestLifecycle{capacityErr: project.ErrInsufficientStorage}
	svc := service.New(&startTestRepository{}, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)

	if _, err := svc.Create(coreaccess.ContextWithSystemActor(context.Background()), service.CreateInput{Name: "  "}, ""); !errors.Is(err, project.ErrNameRequired) {
		t.Fatalf("Create() error = %v, want ErrNameRequired", err)
	}
}

func TestProjectNameRejectsReservedSeparator(t *testing.T) {
	for _, name := range []string{"game--head", "--start", "end--", "a---b"} {
		repo := &startTestRepository{meta: service.Meta{ID: "abcd", Name: "original"}}
		lifecycle := &startTestLifecycle{capacityErr: project.ErrInsufficientStorage}
		svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
		if _, err := svc.Create(coreaccess.ContextWithSystemActor(context.Background()), service.CreateInput{Name: name}, ""); !errors.Is(err, project.ErrReservedNameSeparator) {
			t.Fatalf("Create(%q): %v", name, err)
		}
		if _, err := svc.Update(coreaccess.ContextWithSystemActor(context.Background()), "abcd", service.UpdateInput{Name: &name}); !errors.Is(err, project.ErrReservedNameSeparator) {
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
		svc := service.New(repo, service.ContainerDependencies{}, nil, nil)
		meta, err := svc.Create(coreaccess.ContextWithSystemActor(context.Background()), service.CreateInput{Name: "demo"}, "")
		if err != nil || meta.CreatedRelease != tc.want {
			t.Fatalf("build %s: createdRelease=%q err=%v", tc.build, meta.CreatedRelease, err)
		}
	}
}
