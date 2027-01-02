package tests

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/integration/upstream"
)

// Use regular sockets so both SSH peers can write their version first.
func tcpPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	a, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	b, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	for _, conn := range []net.Conn{a, b} {
		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	return a, b
}

// streamAdapter uses a real client connection on one side of the broker
// and a local test server's socket on the other. The broker still verifies
// the TLS hostname and root as in production.
func streamAdapter(t *testing.T, dest vault.Secret, value string) (client, server net.Conn, config *tls.Config, result <-chan error, cancel context.CancelFunc) {
	t.Helper()
	tlsServer := httptest.NewTLSServer(nil)
	tlsServer.Close()
	config = tlsServer.TLS.Clone()
	pool := x509.NewCertPool()
	pool.AddCert(tlsServer.Certificate())
	client, local := tcpPair(t)
	server, remote := tcpPair(t)
	adapter := upstream.New(
		upstream.WithTLS(&tls.Config{RootCAs: pool}),
		upstream.WithDialer(func(_ context.Context, network, addr string) (net.Conn, error) {
			if network != "tcp" || addr != net.JoinHostPort(dest.Host, strconv.Itoa(dest.Port)) {
				t.Errorf("unexpected destination %q %q", network, addr)
				return nil, vault.ErrBlockedAddress
			}
			return remote, nil
		}))
	ctx, cancel := context.WithCancel(t.Context())
	out := make(chan error, 1)
	go func() { out <- adapter.Serve(ctx, local, dest, value) }()
	t.Cleanup(cancel)
	return client, server, config, out, cancel
}

func TestStreamAdapterOnlyDialsPublicTCPAddresses(t *testing.T) {
	client := upstream.New()
	for _, addr := range []string{"127.0.0.1:22", "10.0.0.1:25", "[::1]:5432", "[::ffff:192.168.3.2]:3306", "[64:ff9b::7f00:1]:5432"} {
		if _, err := client.DialContext(t.Context(), "tcp", addr); !errors.Is(err, vault.ErrBlockedAddress) {
			t.Errorf("%s returned %v", addr, err)
		}
	}
	if _, err := client.DialContext(t.Context(), "unix", "/tmp/socket"); !errors.Is(err, vault.ErrBlockedAddress) {
		t.Errorf("unix socket returned %v", err)
	}
}
