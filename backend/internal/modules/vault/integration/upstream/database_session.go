package upstream

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
)

// databaseSession retains only the local protocol state needed to finish
// startup. No credentials or connection options from the client go upstream.
type databaseSession struct {
	client     net.Conn
	postgres   *pgproto3.Backend
	mysqlFlags uint32
}

// acceptDatabase validates the local startup packet before logging in.
func acceptDatabase(client net.Conn, secret vault.Secret) (*databaseSession, error) {
	if secret.Protocol == "mysql" {
		flags, err := acceptMySQL(client, secret)
		return &databaseSession{client: client, mysqlFlags: flags}, err
	}
	backend := pgproto3.NewBackend(client, client)
	// libpq may try GSS encryption and SSL before the ordinary startup.
	// Only the upstream leg uses TLS.
	for range 3 {
		request, err := backend.ReceiveStartupMessage()
		if err != nil {
			return nil, err
		}
		switch msg := request.(type) {
		case *pgproto3.SSLRequest, *pgproto3.GSSEncRequest:
			if _, err := client.Write([]byte("N")); err != nil {
				return nil, err
			}
		case *pgproto3.StartupMessage:
			user, db := msg.Parameters["user"], msg.Parameters["database"]
			if db == "" {
				db = user
			}
			if user != secret.Username || db != secret.Database {
				return nil, vault.ErrAccess
			}
			return &databaseSession{client: client, postgres: backend}, nil
		default:
			return nil, vault.ErrInvalidRequest
		}
	}
	return nil, vault.ErrInvalidRequest
}

// login authenticates to the saved endpoint using verified TLS. Relay begins
// only after the two independent handshakes have finished.
func (s *databaseSession) login(ctx context.Context, remote net.Conn, config *tls.Config, secret vault.Secret, value string) (net.Conn, error) {
	if s.postgres == nil {
		return loginMySQL(ctx, s.client, remote, config, secret, value, s.mysqlFlags)
	}
	// Parse a fixed template as pgx requires. Supply all credentials and
	// destination fields structurally, with no DSN interpolation or fallback.
	cfg, err := pgconn.ParseConfig("user=vault dbname=vault password=unused host=localhost sslmode=verify-full sslrootcert=system sslcertmode=disable")
	if err != nil {
		return nil, err
	}
	cfg.User, cfg.Password, cfg.Database = secret.Username, value, secret.Database
	cfg.Host, cfg.Port = secret.Host, uint16(secret.Port)
	cfg.TLSConfig, cfg.Fallbacks = config, nil
	cfg.RequireAuth = "password,md5,scram-sha-256"
	cfg.MaxProtocolMessageBodyLen = 1 << 20
	cfg.RuntimeParams = map[string]string{"client_encoding": "UTF8"}
	cfg.LookupFunc = func(context.Context, string) ([]string, error) { return []string{secret.Host}, nil }
	cfg.DialFunc = func(context.Context, string, string) (net.Conn, error) { return remote, nil }
	conn, err := pgconn.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := conn.SyncConn(ctx); err != nil {
		return nil, err
	}
	session, err := conn.Hijack()
	if err != nil {
		return nil, err
	}
	// Generate the local startup reply. The upstream cancellation key and
	// all authentication messages stay on the host.
	s.postgres.Send(&pgproto3.AuthenticationOk{})
	for name, status := range session.ParameterStatuses {
		s.postgres.Send(&pgproto3.ParameterStatus{Name: name, Value: status})
	}
	s.postgres.Send(&pgproto3.ReadyForQuery{TxStatus: session.TxStatus})
	return session.Conn, s.postgres.Flush()
}

// relayDatabase carries only the post-login traffic. Serve closes both
// sockets when either side disconnects, the context ends or access changes.
func relayDatabase(client, remote net.Conn) error {
	if err := client.SetDeadline(time.Time{}); err != nil {
		return err
	}
	if err := remote.SetDeadline(time.Time{}); err != nil {
		return err
	}
	finished := make(chan error, 2)
	relay := func(to, from net.Conn) {
		_, err := io.Copy(to, from)
		finished <- err
	}
	go relay(client, remote)
	go relay(remote, client)
	return <-finished
}
