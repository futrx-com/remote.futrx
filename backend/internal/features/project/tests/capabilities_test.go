package tests

import (
	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

func TestCapabilitiesDenyBeforeRepositoryOrContainerIO(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  coreaccess.Key
		call func(*service.Service) error
	}{
		{"secrets read", project.PermissionSecretsManage, func(s *service.Service) error { _, e := s.ListSecrets(context.Background(), "abcd"); return e }},
		{"secrets set", project.PermissionSecretsManage, func(s *service.Service) error {
			_, e := s.SetSecret(context.Background(), "abcd", "KEY", "private")
			return e
		}},
		{"secrets delete", project.PermissionSecretsManage, func(s *service.Service) error { return s.DeleteSecret(context.Background(), "abcd", "KEY") }},
		{"rename", project.PermissionControlsManage, func(s *service.Service) error {
			_, e := s.Update(context.Background(), "abcd", service.UpdateInput{})
			return e
		}},
		{"delete", project.PermissionControlsManage, func(s *service.Service) error { return s.Delete(context.Background(), "abcd") }},
		{"limits", project.PermissionControlsManage, func(s *service.Service) error {
			_, e := s.SetContainerLimits(context.Background(), "abcd", service.ContainerLimits{})
			return e
		}},
		{"upgrade", project.PermissionControlsManage, func(s *service.Service) error { _, e := s.Upgrade(context.Background(), "abcd", false); return e }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := &recordingAuthorizer{err: coreaccess.ErrDenied}
			s := service.New(nil, service.ContainerDependencies{}, nil, nil, service.WithAuthorizer(policy))
			if err := tc.call(s); !errors.Is(err, coreaccess.ErrDenied) {
				t.Fatal(err)
			}
			checks := policy.recorded()
			if len(checks) != 1 || checks[0].Permission != tc.key || checks[0].Scope != coreaccess.ProjectScope("abcd") {
				t.Fatal(checks)
			}
		})
	}
}
