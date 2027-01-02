package service

import (
	"context"
	"net"

	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// ApplicationSecrets is implemented by the vault. Only Core supplies identity.
type ApplicationSecrets interface {
	ApplicationMail
	ApplicationList(ctx context.Context, project, app string) ([]api.SecretInfo, error)
	ApplicationHTTP(ctx context.Context, project, app string, request api.SecretHTTPRequest) (api.SecretHTTPResponse, error)
	ApplicationDial(ctx context.Context, project, app, key string) (net.Conn, error)
}

// requestSecrets belongs to a single authenticated invocation of the host.
type requestSecrets struct {
	ctx          context.Context
	vault        ApplicationSecrets
	project, app string
	post         bool
	mail         api.Mail
}

// Mail shares the original handler's action-specific grants.
func (s *requestSecrets) Mail() api.Mail { return s.mail }

// List returns the project's login names and protocol metadata.
func (s *requestSecrets) List(call context.Context) ([]api.SecretInfo, error) {
	ctx, cancel := s.operation(call)
	defer cancel()
	return s.vault.ApplicationList(ctx, s.project, s.app)
}

// HTTP uses the vault's existing destination and redaction rules.
func (s *requestSecrets) HTTP(call context.Context, in api.SecretHTTPRequest) (api.SecretHTTPResponse, error) {
	if !s.post {
		return api.SecretHTTPResponse{}, api.ErrSecretUnavailable
	}
	ctx, cancel := s.operation(call)
	defer cancel()
	return s.vault.ApplicationHTTP(ctx, s.project, s.app, in)
}

// Dial closes the session on caller cancellation, request end or revocation.
func (s *requestSecrets) Dial(call context.Context, key string) (net.Conn, error) {
	if !s.post {
		return nil, api.ErrSecretUnavailable
	}
	ctx, cancel := s.operation(call)
	conn, err := s.vault.ApplicationDial(ctx, s.project, s.app, key)
	if err != nil {
		cancel()
		return nil, err
	}
	context.AfterFunc(ctx, cancel)
	return conn, nil
}

// operation keeps Core's actor and deadline and honors earlier client cancellation.
func (s *requestSecrets) operation(call context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(s.ctx)
	stop := context.AfterFunc(call, cancel)
	if call.Err() != nil {
		cancel()
	}
	return ctx, func() { stop(); cancel() }
}
