// Package upstream sends the vault gateway's requests to the sites its
// secrets are for.
package upstream

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// Client sends one request per call. It follows no redirect, so a value
// never travels to a site nobody chose, and connects only to addresses
// outside this server and its private networks: the gateway runs on the
// host, where an agent must not get to choose what is reached.
type Client struct {
	transport *http.Transport
	blocked   []netip.Prefix
}

// Option configures a Client.
type Option func(*Client)

// New returns a Client that trusts the system's certificate authorities.
func New(options ...Option) *Client {
	client := &Client{blocked: specialNetworks()}
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second, Control: client.admit}
	client.transport = &http.Transport{
		// Proxy stays nil: a proxy would resolve the name itself, past admit.
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 5 * time.Minute,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       time.Minute,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
	}
	for _, option := range options {
		option(client)
	}
	return client
}

// specialNetworks returns the special-purpose networks netip's own checks
// leave out, including those that carry an IPv4 address inside an IPv6 one.
func specialNetworks() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("::/96"),
		netip.MustParsePrefix("fec0::/10"),
		netip.MustParsePrefix("64:ff9b::/96"),
		netip.MustParsePrefix("64:ff9b:1::/48"),
		netip.MustParsePrefix("2001::/32"),
		netip.MustParsePrefix("2002::/16"),
	}
}

// WithTLS replaces the TLS settings, so tests can trust a local server.
func WithTLS(config *tls.Config) Option {
	return func(c *Client) { c.transport.TLSClientConfig = config }
}

// WithDialer replaces how connections are made, so tests can reach a local
// server under a public name.
func WithDialer(dial func(ctx context.Context, network, address string) (net.Conn, error)) Option {
	return func(c *Client) { c.transport.DialContext = dial }
}

// Do sends request and returns the site's answer as it arrives.
func (c *Client) Do(ctx context.Context, request service.UpstreamRequest) (service.Response, error) {
	outgoing := (&http.Request{
		Method:        request.Method,
		URL:           request.URL,
		Host:          request.URL.Host,
		Header:        http.Header(request.Header),
		Body:          request.Body,
		ContentLength: request.ContentLength,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
	}).WithContext(ctx)
	if request.ContentLength == 0 {
		outgoing.Body = nil
	}
	// The transport answers a redirect as it is; only http.Client follows.
	response, err := c.transport.RoundTrip(outgoing)
	if err != nil {
		return service.Response{}, err
	}
	return service.Response{Status: response.StatusCode, Header: map[string][]string(response.Header), Body: response.Body}, nil
}

// admit refuses a connection by the address it is about to use, after name
// resolution, so a name that changes its answer cannot get around it.
func (c *Client) admit(_, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return vault.ErrBlockedAddress
	}
	ip := target.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return vault.ErrBlockedAddress
	}
	for _, network := range c.blocked {
		if network.Contains(ip) {
			return vault.ErrBlockedAddress
		}
	}
	// The server's own public address reaches ports its firewall hides.
	own, err := net.InterfaceAddrs()
	if err != nil {
		return vault.ErrBlockedAddress
	}
	for _, addr := range own {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil && prefix.Addr().Unmap() == ip {
			return vault.ErrBlockedAddress
		}
	}
	return nil
}
