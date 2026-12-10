package tests

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/integration/webpush"
)

func TestPublicDialerRejectsPrivateAndMixedDNSAnswers(t *testing.T) {
	for _, addresses := range [][]netip.Addr{
		{netip.MustParseAddr("127.0.0.1")},
		{netip.MustParseAddr("10.0.0.4")},
		{netip.MustParseAddr("169.254.169.254")},
		{netip.MustParseAddr("100.64.0.1")},
		{netip.MustParseAddr("64:ff9b::a00:1")},
		{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("192.168.1.20")},
	} {
		dialed := false
		dialer := webpush.NewPublicDialer(
			func(context.Context, string, string) ([]netip.Addr, error) { return addresses, nil },
			func(context.Context, string, string) (net.Conn, error) {
				dialed = true
				return nil, errors.New("unexpected dial")
			},
		)
		_, err := dialer.DialContext(context.Background(), "tcp", "push.example.com:443")
		if !errors.Is(err, push.ErrUnsafeEndpoint) {
			t.Fatalf("DialContext() error = %v, want ErrUnsafeEndpoint for %v", err, addresses)
		}
		if dialed {
			t.Fatalf("DialContext() dialed an answer from %v", addresses)
		}
	}
}

// An IP literal is checked as it is, without a DNS lookup.
func TestPublicDialerChecksAnIPLiteralWithoutALookup(t *testing.T) {
	dialer := webpush.NewPublicDialer(
		func(context.Context, string, string) ([]netip.Addr, error) {
			t.Fatal("an IP literal was looked up")
			return nil, nil
		},
		func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("a private IP literal was dialed")
			return nil, nil
		},
	)
	if _, err := dialer.DialContext(context.Background(), "tcp", "10.0.0.1:443"); !errors.Is(err, push.ErrUnsafeEndpoint) {
		t.Fatalf("DialContext() error = %v, want ErrUnsafeEndpoint", err)
	}
}

func TestPublicDialerPinsTheValidatedDNSAnswer(t *testing.T) {
	wantAddress := netip.MustParseAddr("93.184.216.34")
	wantErr := errors.New("stop after observing address")
	var dialed string
	dialer := webpush.NewPublicDialer(
		func(_ context.Context, network, host string) ([]netip.Addr, error) {
			if network != "ip" || host != "push.example.com" {
				t.Fatalf("lookup = %q %q", network, host)
			}
			return []netip.Addr{wantAddress}, nil
		},
		func(_ context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" {
				t.Fatalf("network = %q", network)
			}
			dialed = address
			return nil, wantErr
		},
	)

	_, err := dialer.DialContext(context.Background(), "tcp", "push.example.com:443")
	if !errors.Is(err, wantErr) {
		t.Fatalf("DialContext() error = %v, want %v", err, wantErr)
	}
	if dialed != "93.184.216.34:443" {
		t.Fatalf("dialed address = %q", dialed)
	}
}

func TestPublicDialerReportsAFailedOrEmptyLookup(t *testing.T) {
	for name, lookup := range map[string]webpush.LookupFunc{
		"failed": func(context.Context, string, string) ([]netip.Addr, error) { return nil, errors.New("no such host") },
		"empty":  func(context.Context, string, string) ([]netip.Addr, error) { return nil, nil },
	} {
		t.Run(name, func(t *testing.T) {
			dialer := webpush.NewPublicDialer(lookup, func(context.Context, string, string) (net.Conn, error) {
				t.Fatal("dialed without a validated answer")
				return nil, nil
			})
			if _, err := dialer.DialContext(context.Background(), "tcp", "push.example.com:443"); err == nil {
				t.Fatal("DialContext() succeeded without an address")
			}
		})
	}
}

func TestSafeHTTPClientDisablesProxyAndRedirects(t *testing.T) {
	client := webpush.NewSafeHTTPClient()
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T", client.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("safe push transport inherited an HTTP proxy")
	}
	if err := client.CheckRedirect(&http.Request{}, []*http.Request{{}}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect() error = %v, want ErrUseLastResponse", err)
	}
	// The pinned dialer is the transport's only way out.
	if _, err := transport.DialContext(context.Background(), "tcp", "127.0.0.1:443"); !errors.Is(err, push.ErrUnsafeEndpoint) {
		t.Fatalf("DialContext() error = %v, want ErrUnsafeEndpoint", err)
	}
}

func TestPublicDialerRejectsAnAddressWithoutAPort(t *testing.T) {
	dialer := webpush.NewPublicDialer(
		func(context.Context, string, string) ([]netip.Addr, error) {
			t.Fatal("looked up an address it could not parse")
			return nil, nil
		},
		func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("dialed an address it could not parse")
			return nil, nil
		},
	)
	if _, err := dialer.DialContext(context.Background(), "tcp", "push.example.com"); err == nil {
		t.Fatal("DialContext() accepted an address without a port")
	}
}

// A zoned address names an interface on this machine, not a public host.
func TestPublicDialerRejectsAZonedAddress(t *testing.T) {
	dialer := webpush.NewPublicDialer(
		func(context.Context, string, string) ([]netip.Addr, error) { return nil, nil },
		func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("a zoned address was dialed")
			return nil, nil
		},
	)
	if _, err := dialer.DialContext(context.Background(), "tcp", "[2606:4700::1%eth0]:443"); !errors.Is(err, push.ErrUnsafeEndpoint) {
		t.Fatalf("DialContext() error = %v, want ErrUnsafeEndpoint", err)
	}
}

// When one validated answer cannot be reached the next is tried, and the
// connection that succeeds is the one returned.
func TestPublicDialerFallsBackToTheNextValidatedAnswer(t *testing.T) {
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	var dialed []string
	dialer := webpush.NewPublicDialer(
		func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("2606:2800:220:1::1")}, nil
		},
		func(_ context.Context, _, address string) (net.Conn, error) {
			dialed = append(dialed, address)
			if len(dialed) == 1 {
				return nil, errors.New("connection refused")
			}
			return client, nil
		},
	)

	connection, err := dialer.DialContext(context.Background(), "tcp", "push.example.com:443")
	if err != nil || connection != client {
		t.Fatalf("DialContext() = %v, %v; want the second answer's connection", connection, err)
	}
	if len(dialed) != 2 || dialed[0] != "93.184.216.34:443" || dialed[1] != "[2606:2800:220:1::1]:443" {
		t.Fatalf("dialed %v, want both answers in order", dialed)
	}
}
