package rpc

import (
	"context"
	"net/rpc"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// MailArgs bounds an operation by the application's deadline as well as
// the host request, which always imposes its own timeout.
type MailArgs struct {
	Request  applications.MailRequest
	Deadline time.Time
}

// mailServer owns one callback connection per invocation of Handle.
type mailServer struct {
	ctx  context.Context
	mail applications.Mail
}

// serveSecrets closes the stream on return even if the child retained its end.
func serveSecrets(ctx context.Context, broker streamBroker, id uint32, mail applications.Mail, secrets applications.Secrets) {
	conn, err := broker.Accept(id)
	if err != nil {
		return
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	server := rpc.NewServer()
	if secrets != nil {
		if err := server.RegisterName("Secrets", &secretsServer{ctx: ctx, broker: broker, secrets: secrets}); err != nil {
			return
		}
	}
	if err := server.RegisterName("Plugin", &mailServer{ctx: ctx, mail: mail}); err == nil {
		server.ServeConn(conn)
	}
}

// Do forwards only successful results. A provider error or a panic may
// contain sensitive login details, so neither may cross the callback.
func (s *mailServer) Do(args MailArgs, reply *applications.MailResult) error {
	ctx := s.ctx
	if !args.Deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, args.Deadline)
		defer cancel()
	}
	if ctx.Err() != nil {
		return applications.ErrMailUnavailable
	}
	result, err := recovered(func() (applications.MailResult, error) {
		return s.mail.Do(ctx, args.Request)
	})
	if err != nil {
		return applications.ErrMailUnavailable
	}
	*reply = result
	return nil
}

// mailClient belongs to the backend for one request.
type mailClient struct {
	client *rpc.Client
}

// Do runs an operation with the deadline imposed by the backend.
func (c *mailClient) Do(ctx context.Context, in applications.MailRequest) (applications.MailResult, error) {
	if err := ctx.Err(); err != nil {
		return applications.MailResult{}, err
	}
	deadline, _ := ctx.Deadline()
	var result applications.MailResult
	call := c.client.Go("Plugin.Do", MailArgs{Request: in, Deadline: deadline}, &result, nil)
	select {
	case <-ctx.Done():
		return applications.MailResult{}, ctx.Err()
	case done := <-call.Done:
		if done.Error != nil {
			return applications.MailResult{}, applications.ErrMailUnavailable
		}
		return result, nil
	}
}
