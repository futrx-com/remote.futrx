package rpc

import (
	"context"
	"io"
	"net"
	"net/rpc"
	"time"

	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// SecretArgs carries only the operation parameters. The host supplies identity.
type SecretArgs struct {
	Deadline time.Time
	Request  api.SecretHTTPRequest
	Key      string
}

type secretsServer struct {
	ctx     context.Context
	broker  streamBroker
	secrets api.Secrets
}

type secretsClient struct {
	client *rpc.Client
	broker streamBroker
	mail   api.Mail
}

func (s *secretsServer) context(deadline time.Time) (context.Context, context.CancelFunc) {
	if deadline.IsZero() {
		return context.WithCancel(s.ctx)
	}
	return context.WithDeadline(s.ctx, deadline)
}

// secretResult prevents partial results and private errors crossing the broker.
func secretResult[T any](ctx context.Context, reply *T, run func() (T, error)) error {
	if ctx.Err() != nil {
		return api.ErrSecretUnavailable
	}
	value, err := recovered(run)
	if err != nil || ctx.Err() != nil {
		return api.ErrSecretUnavailable
	}
	*reply = value
	return nil
}

func (s *secretsServer) List(args SecretArgs, reply *[]api.SecretInfo) error {
	ctx, cancel := s.context(args.Deadline)
	defer cancel()
	return secretResult(ctx, reply, func() ([]api.SecretInfo, error) {
		return s.secrets.List(ctx)
	})
}

func (s *secretsServer) HTTP(args SecretArgs, reply *api.SecretHTTPResponse) error {
	ctx, cancel := s.context(args.Deadline)
	defer cancel()
	return secretResult(ctx, reply, func() (api.SecretHTTPResponse, error) {
		return s.secrets.HTTP(ctx, args.Request)
	})
}

// Dial allocates the stream on the host. A child cannot select another
// operation's connection. The request deadline also bounds the open session.
func (s *secretsServer) Dial(args SecretArgs, reply *uint32) error {
	ctx, cancel := s.context(args.Deadline)
	if ctx.Err() != nil || s.broker == nil {
		cancel()
		return api.ErrSecretUnavailable
	}
	upstream, err := recovered(func() (net.Conn, error) { return s.secrets.Dial(ctx, args.Key) })
	if err != nil || upstream == nil {
		cancel()
		return api.ErrSecretUnavailable
	}
	id := s.broker.NextId()
	*reply = id
	go func() {
		defer cancel()
		defer upstream.Close()
		client, err := s.broker.Accept(id)
		if err != nil {
			return
		}
		defer client.Close()
		stop := context.AfterFunc(ctx, func() { client.Close(); upstream.Close() })
		defer stop()
		go func() { _, _ = io.Copy(upstream, client); cancel() }()
		_, _ = io.Copy(client, upstream)
	}()
	return nil
}

func (c *secretsClient) call(ctx context.Context, method string, args SecretArgs, reply any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	args.Deadline, _ = ctx.Deadline()
	call := c.client.Go("Secrets."+method, args, reply, nil)
	select {
	case <-ctx.Done():
		// The RPC decoder can still write reply. Callers discard it on error.
		return ctx.Err()
	case result := <-call.Done:
		if result.Error != nil {
			return api.ErrSecretUnavailable
		}
		return nil
	}
}

func (c *secretsClient) List(ctx context.Context) ([]api.SecretInfo, error) {
	var list []api.SecretInfo
	if err := c.call(ctx, "List", SecretArgs{}, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (c *secretsClient) HTTP(ctx context.Context, in api.SecretHTTPRequest) (api.SecretHTTPResponse, error) {
	var response api.SecretHTTPResponse
	if err := c.call(ctx, "HTTP", SecretArgs{Request: in}, &response); err != nil {
		return api.SecretHTTPResponse{}, err
	}
	return response, nil
}

func (c *secretsClient) Dial(ctx context.Context, key string) (net.Conn, error) {
	var id uint32
	if err := c.call(ctx, "Dial", SecretArgs{Key: key}, &id); err != nil {
		return nil, err
	}
	conn, err := c.broker.Dial(id)
	if err != nil {
		return nil, api.ErrSecretUnavailable
	}
	context.AfterFunc(ctx, func() { conn.Close() })
	return conn, nil
}

func (c *secretsClient) Mail() api.Mail { return c.mail }
