package project

import (
	"context"
	"errors"
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"testing"
)

func TestCapabilitiesDenyBeforeRepositoryOrContainerIO(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  rbac.Key
		call func(*Service) error
	}{
		{"secrets read", PermissionSecretsManage, func(s *Service) error { _, e := s.ListSecrets(context.Background(), "abcd"); return e }},
		{"secrets set", PermissionSecretsManage, func(s *Service) error { _, e := s.SetSecret(context.Background(), "abcd", "KEY", "private"); return e }},
		{"secrets delete", PermissionSecretsManage, func(s *Service) error { return s.DeleteSecret(context.Background(), "abcd", "KEY") }},
		{"rename", PermissionControlsManage, func(s *Service) error { _, e := s.Update(context.Background(), "abcd", UpdateInput{}); return e }},
		{"delete", PermissionControlsManage, func(s *Service) error { return s.Delete(context.Background(), "abcd") }},
		{"limits", PermissionControlsManage, func(s *Service) error {
			_, e := s.SetContainerLimits(context.Background(), "abcd", ContainerLimits{})
			return e
		}},
		{"upgrade", PermissionControlsManage, func(s *Service) error { _, e := s.Upgrade(context.Background(), "abcd", false); return e }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := &recordingAuthorizer{err: rbac.ErrDenied}
			s := New(nil, ContainerDependencies{}, nil, nil, WithAuthorizer(policy))
			if err := tc.call(s); !errors.Is(err, rbac.ErrDenied) {
				t.Fatal(err)
			}
			checks := policy.recorded()
			if len(checks) != 1 || checks[0].Permission != tc.key || checks[0].Scope != rbac.ProjectScope("abcd") {
				t.Fatal(checks)
			}
		})
	}
}
