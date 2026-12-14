package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/credentials"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/profiles"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

type credentialsRecordingTransfer struct {
	calls []string
	errs  map[string]error
}

func (t *credentialsRecordingTransfer) record(operation, containerName string, spec harnessprovisioning.CredentialSpec) error {
	call := operation + " " + containerName + " " + spec.Name
	t.calls = append(t.calls, call)
	return t.errs[call]
}

func (t *credentialsRecordingTransfer) EnsureFiles(_ context.Context, containerName string, spec harnessprovisioning.CredentialSpec) error {
	return t.record("ensure files", containerName, spec)
}

func (t *credentialsRecordingTransfer) EnsureDirectory(_ context.Context, containerName string, spec harnessprovisioning.CredentialSpec) error {
	return t.record("ensure directory", containerName, spec)
}

func (t *credentialsRecordingTransfer) SyncFilesFromContainer(_ context.Context, containerName string, spec harnessprovisioning.CredentialSpec) error {
	return t.record("sync files", containerName, spec)
}

func (t *credentialsRecordingTransfer) SyncDirectoryFromContainer(_ context.Context, containerName string, spec harnessprovisioning.CredentialSpec) error {
	return t.record("sync directory", containerName, spec)
}

func TestCredentialsEnsureRegisteredKeepsProfileOrderAndJoinsNamedErrors(t *testing.T) {
	alphaErr := errors.New("alpha failed")
	betaErr := errors.New("beta failed")
	transfer := &credentialsRecordingTransfer{errs: map[string]error{
		"ensure files c1 alpha":    alphaErr,
		"ensure directory c1 beta": betaErr,
	}}
	catalog := profiles.NewCatalog([]harnessprovisioning.Profile{
		{Credentials: harnessprovisioning.CredentialSpec{Name: "empty", SeedOnLaunch: true}},
		{Credentials: harnessprovisioning.CredentialSpec{
			Name:  "not-seeded",
			Files: []harnessprovisioning.CredentialFile{{HostPath: "ignored"}},
		}},
		{Credentials: harnessprovisioning.CredentialSpec{
			Name:         "alpha",
			SeedOnLaunch: true,
			Files:        []harnessprovisioning.CredentialFile{{HostPath: "alpha.json"}},
		}},
		{Credentials: harnessprovisioning.CredentialSpec{
			Name:         "beta",
			SeedOnLaunch: true,
			Directory:    &harnessprovisioning.CredentialDirectory{HostPath: "beta"},
		}},
	})

	err := credentials.New(catalog, transfer).EnsureRegistered(context.Background(), "c1")

	wantCalls := []string{"ensure files c1 alpha", "ensure directory c1 beta"}
	if !reflect.DeepEqual(transfer.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", transfer.calls, wantCalls)
	}
	if err == nil || err.Error() != "alpha: alpha failed\nbeta: beta failed" {
		t.Fatalf("EnsureRegistered error = %v, want joined named errors", err)
	}
	if !errors.Is(err, alphaErr) || !errors.Is(err, betaErr) {
		t.Fatalf("EnsureRegistered error = %v, want both wrapped causes", err)
	}
}

func TestCredentialsEnsureAndSyncDispatchByCredentialShapeWithoutRewrapping(t *testing.T) {
	fileEnsureErr := errors.New("ensure files failed")
	directoryEnsureErr := errors.New("ensure directory failed")
	fileSyncErr := errors.New("sync files failed")
	directorySyncErr := errors.New("sync directory failed")
	transfer := &credentialsRecordingTransfer{errs: map[string]error{
		"ensure files c1 files":         fileEnsureErr,
		"ensure directory c1 directory": directoryEnsureErr,
		"sync files c1 files":           fileSyncErr,
		"sync directory c1 directory":   directorySyncErr,
	}}
	svc := credentials.New(profiles.NewCatalog(nil), transfer)
	files := harnessprovisioning.CredentialSpec{Name: "files"}
	directory := harnessprovisioning.CredentialSpec{
		Name:      "directory",
		Directory: &harnessprovisioning.CredentialDirectory{},
	}

	checks := []struct {
		name string
		run  func() error
		want error
	}{
		{name: "ensure files", run: func() error {
			return svc.Ensure(context.Background(), "c1", files)
		}, want: fileEnsureErr},
		{name: "ensure directory", run: func() error {
			return svc.Ensure(context.Background(), "c1", directory)
		}, want: directoryEnsureErr},
		{name: "sync files", run: func() error {
			return svc.SyncFromContainer(context.Background(), "c1", files)
		}, want: fileSyncErr},
		{name: "sync directory", run: func() error {
			return svc.SyncFromContainer(context.Background(), "c1", directory)
		}, want: directorySyncErr},
	}

	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			if got := check.run(); got != check.want {
				t.Fatalf("error = %v, want original %v", got, check.want)
			}
		})
	}

	wantCalls := []string{
		"ensure files c1 files",
		"ensure directory c1 directory",
		"sync files c1 files",
		"sync directory c1 directory",
	}
	if !reflect.DeepEqual(transfer.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", transfer.calls, wantCalls)
	}
}
