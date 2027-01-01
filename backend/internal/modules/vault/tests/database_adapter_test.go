package tests

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/go-mysql-org/go-mysql/mysql"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
)

// Connect using the same drivers as an ordinary tool in the container.
// Neither driver receives a password or any special authentication hooks.
func databaseTool(t *testing.T, dest vault.Secret, client net.Conn) <-chan error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	dial := func(context.Context, string, string) (net.Conn, error) { return client, nil }
	result := make(chan error, 1)
	go func() {
		if dest.Protocol == "postgresql" {
			cfg, err := pgconn.ParseConfig("host=127.0.0.1 sslmode=disable")
			if err != nil {
				result <- err
				return
			}
			cfg.User, cfg.Password, cfg.Database = dest.Username, "", dest.Database
			cfg.DialFunc = dial
			conn, err := pgconn.ConnectConfig(ctx, cfg)
			if err != nil {
				result <- err
				return
			}
			defer conn.Close(ctx)
			if len(conn.SecretKey()) > 0 || conn.ParameterStatus("server_version") != "15.0" {
				result <- errors.New("unexpected local PostgreSQL startup")
				return
			}
			_, err = conn.Exec(ctx, "SELECT 1").ReadAll()
			result <- err
			return
		}
		cfg := mysqldriver.NewConfig()
		cfg.User, cfg.DBName, cfg.DialFunc = dest.Username, dest.Database, dial
		connector, err := mysqldriver.NewConnector(cfg)
		if err != nil {
			result <- err
			return
		}
		conn, err := connector.Connect(ctx)
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		result <- conn.(driver.Pinger).Ping(ctx)
	}()
	return result
}

func TestPostgreSQLAdapterRequiresTLSAndHandlesAuthenticationOnHost(t *testing.T) {
	dest := vault.Secret{Protocol: "postgresql", Host: "example.com", Port: 5432, Username: "reader", Database: "reports"}
	client, server, config, _, _ := streamAdapter(t, dest, "local-test-password")
	result := databaseTool(t, dest, client)
	pg := pgproto3.NewBackend(server, server)
	msg, err := pg.ReceiveStartupMessage()
	if _, ok := msg.(*pgproto3.SSLRequest); !ok || err != nil {
		t.Fatalf("expected TLS request, got %T, %v", msg, err)
	}
	server.Write([]byte("S"))
	secure := tls.Server(server, config)
	pg = pgproto3.NewBackend(secure, secure)
	msg, err = pg.ReceiveStartupMessage()
	start, ok := msg.(*pgproto3.StartupMessage)
	if err != nil || !ok || start.Parameters["user"] != dest.Username || start.Parameters["database"] != dest.Database {
		t.Fatalf("unexpected PostgreSQL startup: %T %v", msg, err)
	}
	pg.SetAuthType(pgproto3.AuthTypeCleartextPassword)
	pg.Send(&pgproto3.AuthenticationCleartextPassword{})
	if err := pg.Flush(); err != nil {
		t.Fatal(err)
	}
	msg, err = pg.Receive()
	if pwd, ok := msg.(*pgproto3.PasswordMessage); !ok || err != nil || pwd.Password != "local-test-password" {
		t.Fatalf("unexpected password response: %T %v", msg, err)
	}
	pg.Send(&pgproto3.AuthenticationOk{})
	pg.Send(&pgproto3.BackendKeyData{ProcessID: 43, SecretKey: []byte{1, 2, 3, 4}})
	pg.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "15.0"})
	pg.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if err := pg.Flush(); err != nil {
		t.Fatal(err)
	}
	msg, err = pg.Receive()
	if query, ok := msg.(*pgproto3.Query); !ok || err != nil || query.String != "SELECT 1" {
		t.Fatalf("unexpected query %T %v", msg, err)
	}
	pg.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
	pg.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if err := pg.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func mysqlSend(t *testing.T, server net.Conn, sequence byte, packet []byte) {
	t.Helper()
	if _, err := server.Write(append([]byte{byte(len(packet)), 0, 0, sequence}, packet...)); err != nil {
		t.Fatal(err)
	}
}

func mysqlReceive(t *testing.T, server net.Conn, sequence byte) []byte {
	t.Helper()
	var header [4]byte
	if _, err := io.ReadFull(server, header[:]); err != nil {
		t.Fatal(err)
	}
	if header[3] != sequence || header[2] != 0 {
		t.Fatal("unexpected MySQL packet")
	}
	data := make([]byte, binary.LittleEndian.Uint16(header[:]))
	if _, err := io.ReadFull(server, data); err != nil {
		t.Fatal(err)
	}
	return data
}

func mysqlGreeting(t *testing.T, server net.Conn, offerTLS bool) {
	greeting := []byte("\x0a8.0.36\x00\x01\x00\x00\x00abcdefgh\x00\xff\xff\x2d\x02\x00\xff\xff\x15")
	greeting = append(greeting, make([]byte, 10)...)
	greeting = append(greeting, "ijklmnopqrst\x00caching_sha2_password\x00"...)
	if !offerTLS {
		greeting[22] &^= byte(mysql.CLIENT_SSL >> 8)
		mysqlSend(t, server, 0, greeting)
		return
	}
	mysqlSend(t, server, 0, greeting)
	request := mysqlReceive(t, server, 1)
	if len(request) != 32 || binary.LittleEndian.Uint32(request)&mysql.CLIENT_SSL == 0 {
		t.Fatal("expected only an SSLRequest before TLS")
	}
}

func TestMySQLAdapterAuthenticatesOverTLSAndRelaysCommands(t *testing.T) {
	for _, path := range []string{"fast", "full", "switch"} {
		t.Run(path, func(t *testing.T) {
			dest := vault.Secret{Protocol: "mysql", Host: "example.com", Port: 3306, Username: "reader", Database: "reports"}
			client, server, config, _, _ := streamAdapter(t, dest, "local-test-password")
			result := databaseTool(t, dest, client)
			mysqlGreeting(t, server, true)
			secure := tls.Server(server, config)
			request := mysqlReceive(t, secure, 2)
			if len(request) < 32 || binary.LittleEndian.Uint32(request)&mysql.CLIENT_CONNECT_WITH_DB == 0 {
				t.Fatal("expected a database in the MySQL handshake")
			}
			user, data, ok := bytes.Cut(request[32:], []byte{0})
			if !ok || string(user) != dest.Username || len(data) == 0 || int(data[0]) >= len(data) {
				t.Fatal("invalid MySQL login")
			}
			end := 1 + int(data[0])
			auth := mysql.CalcCachingSha2Password([]byte("abcdefghijklmnopqrst"), []byte("local-test-password"))
			if !bytes.Equal(data[1:end], auth) {
				t.Fatal("unexpected MySQL auth response")
			}
			db, plugin, ok := bytes.Cut(data[end:], []byte{0})
			if !ok || string(db) != dest.Database || string(plugin) != mysql.AUTH_CACHING_SHA2_PASSWORD+"\x00" {
				t.Fatalf("unexpected MySQL database %q or plugin %q", db, plugin)
			}
			seq := byte(4)
			switch path {
			case "fast":
				mysqlSend(t, secure, 3, []byte{1, 3})
			case "full":
				mysqlSend(t, secure, 3, []byte{1, 4})
				if string(mysqlReceive(t, secure, 4)) != "local-test-password\x00" {
					t.Fatal("unexpected full response")
				}
				seq++
			case "switch":
				mysqlSend(t, secure, 3, []byte("\xfemysql_native_password\x00ABCDEFGHIJKLMNOPQRST\x00"))
				expected := mysql.CalcNativePassword([]byte("ABCDEFGHIJKLMNOPQRST"), []byte("local-test-password"))
				if !bytes.Equal(mysqlReceive(t, secure, 4), expected) {
					t.Fatal("unexpected switch response")
				}
				seq++
			}
			okPacket := []byte{0, 0, 0, 2, 0, 0, 0}
			mysqlSend(t, secure, seq, okPacket)
			if !bytes.Equal(mysqlReceive(t, secure, 0), []byte{mysql.COM_PING}) {
				t.Fatal("expected ping command")
			}
			mysqlSend(t, secure, 1, okPacket)
			if err := <-result; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDatabaseAdaptersRejectChangedIdentitiesAndUntrustedHosts(t *testing.T) {
	for _, protocol := range []string{"postgresql", "mysql"} {
		for _, fail := range []string{"username", "database", "certificate"} {
			t.Run(protocol+"/"+fail, func(t *testing.T) {
				dest := vault.Secret{Protocol: protocol, Host: "mismatch.example", Port: 1234, Username: "reader", Database: "reports"}
				client, server, config, done, _ := streamAdapter(t, dest, "local-test-password")
				if fail == "username" {
					dest.Username = "other"
				}
				if fail == "database" {
					dest.Database = "other"
				}
				result := databaseTool(t, dest, client)
				want := vault.ErrInvalidRequest
				if fail == "certificate" {
					want = vault.ErrUpstream
					if protocol == "mysql" {
						mysqlGreeting(t, server, true)
					} else {
						pg := pgproto3.NewBackend(server, server)
						if _, err := pg.ReceiveStartupMessage(); err != nil {
							t.Fatal(err)
						}
						server.Write([]byte("S"))
					}
					if err := tls.Server(server, config).Handshake(); err == nil {
						t.Fatal("accepted untrusted endpoint")
					}
				}
				if err := <-result; err == nil {
					t.Fatal("unexpected successful connection")
				}
				if err := <-done; !errors.Is(err, want) {
					t.Fatalf("got %v, want %v", err, want)
				}
			})
		}
	}
}

func TestDatabaseAdaptersNeverRetryWithoutTLS(t *testing.T) {
	for _, protocol := range []string{"mysql", "postgresql"} {
		t.Run(protocol, func(t *testing.T) {
			dest := vault.Secret{Protocol: protocol, Host: "example.com", Port: 1234, Username: "reader", Database: "reports"}
			client, server, _, done, _ := streamAdapter(t, dest, "local-test-password")
			result := databaseTool(t, dest, client)
			if protocol == "mysql" {
				mysqlGreeting(t, server, false)
			} else {
				pg := pgproto3.NewBackend(server, server)
				if _, err := pg.ReceiveStartupMessage(); err != nil {
					t.Fatal(err)
				}
				server.Write([]byte("N"))
			}
			if err := <-result; err == nil {
				t.Fatal("connected to a plaintext server")
			}
			if err := <-done; !errors.Is(err, vault.ErrUpstream) {
				t.Fatalf("got %v, want upstream error", err)
			}
			var raw [1]byte
			if n, err := server.Read(raw[:]); n != 0 || !errors.Is(err, io.EOF) {
				t.Fatal("sent data after TLS refusal")
			}
		})
	}
}
