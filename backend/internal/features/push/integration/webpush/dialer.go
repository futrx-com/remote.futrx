package webpush

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
)

// PublicDialer resolves a hostname once, validates every answer, then dials
// one of those exact IPs. Pinning the dial to the checked result prevents a
// second lookup from turning a public hostname into a private target (DNS
// rebinding).
type PublicDialer struct {
	lookup LookupFunc
	dial   DialFunc
}

// LookupFunc resolves host to its addresses, as net.Resolver.LookupNetIP does.
type LookupFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)

// DialFunc connects to address, as net.Dialer.DialContext does.
type DialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// NewPublicDialer returns a dialer that resolves through lookup and connects
// through dial, but only ever to addresses that passed the public check.
func NewPublicDialer(lookup LookupFunc, dial DialFunc) PublicDialer {
	return PublicDialer{lookup: lookup, dial: dial}
}

// NewSafeHTTPClient returns the HTTP client push deliveries must use: it
// connects only to public addresses through a PublicDialer, never through a
// proxy, and never follows a redirect.
func NewSafeHTTPClient() *http.Client {
	networkDialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	dialer := NewPublicDialer(net.DefaultResolver.LookupNetIP, networkDialer.DialContext)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// A configured HTTP proxy could perform its own unchecked DNS lookup and
	// bypass the pinned dialer, so push delivery always connects directly.
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext

	return &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
		// Push endpoints are opaque capabilities, not navigation URLs. Following
		// a redirect would let an otherwise public endpoint redirect into the
		// server's private network.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// DialContext connects to address once every address its host resolves to
// has passed the public check, and returns push.ErrUnsafeEndpoint otherwise.
func (d PublicDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("parse web push address: %w", err)
	}

	addresses, err := d.resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("resolve web push endpoint %q: no addresses", host)
	}
	// Reject the whole hostname when any answer is unsafe. Selecting only a
	// public answer would leave mixed-answer DNS rebinding tricks available.
	for _, address := range addresses {
		if !isPublicAddress(address) {
			return nil, fmt.Errorf("%w: %s resolves to %s", push.ErrUnsafeEndpoint, host, address)
		}
	}

	var dialErrors []error
	for _, resolved := range addresses {
		connection, err := d.dial(ctx, network, net.JoinHostPort(resolved.String(), port))
		if err == nil {
			return connection, nil
		}
		dialErrors = append(dialErrors, err)
	}
	return nil, fmt.Errorf("dial web push endpoint %q: %w", host, errors.Join(dialErrors...))
}

// resolve returns host itself when it is an IP literal, and its DNS answers
// otherwise.
func (d PublicDialer) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if address, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{address}, nil
	}
	addresses, err := d.lookup(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("resolve web push endpoint %q: %w", host, err)
	}
	return addresses, nil
}
