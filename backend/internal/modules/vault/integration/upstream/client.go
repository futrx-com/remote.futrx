// Package upstream connects vault requests and sessions to their saved servers.
package upstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// Client serves one request or session per call. It follows no redirect, so a value
// never travels to a site nobody chose, and connects only to addresses
// outside this server and its private networks: the gateway runs on the
// host, where an agent must not get to choose what is reached.
type Client struct {
	transport *http.Transport
	roots     *x509.CertPool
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
	return func(c *Client) {
		c.transport.TLSClientConfig = config
		c.roots = config.RootCAs
	}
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

// DialContext connects a non-HTTP protocol through the same address checks
// as HTTP. The TCP dialer checks each IP immediately before connecting.
func (c *Client) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if network != "tcp" {
		return nil, vault.ErrBlockedAddress
	}
	return c.transport.DialContext(ctx, network, address)
}

// Serve brokers one session after the service has verified the source
// container. Only the saved destination is dialled. Closing the raw sockets
// on cancellation also interrupts handshakes and blocked writes.
func (c *Client) Serve(ctx context.Context, client net.Conn, secret vault.Secret, value string) error {
	defer client.Close()
	stopClient := context.AfterFunc(ctx, func() { client.Close() })
	defer stopClient()
	end := time.Now().Add(30 * time.Second)
	if err := client.SetDeadline(end); err != nil {
		return vault.ErrInvalidRequest
	}
	// Finish the local handshake before using the protected credential.
	var session *sshSession
	var database *databaseSession
	var err error
	switch secret.Protocol {
	case "ssh":
		session, err = acceptSSH(client, secret, value)
	case "postgresql", "mysql":
		database, err = acceptDatabase(client, secret)
	default:
		return vault.ErrInvalidRequest
	}
	if err != nil {
		return vault.ErrInvalidRequest
	}

	address := net.JoinHostPort(secret.Host, strconv.Itoa(secret.Port))
	dialCtx, stopDial := context.WithDeadline(ctx, end)
	remote, err := c.DialContext(dialCtx, "tcp", address)
	stopDial()
	if err != nil {
		return vault.ErrUpstream
	}
	defer remote.Close()
	stopRemote := context.AfterFunc(ctx, func() { remote.Close() })
	defer stopRemote()
	if err = remote.SetDeadline(end); err != nil {
		return vault.ErrUpstream
	}

	if session != nil {
		err = session.run(client, remote, address, secret.Username)
	} else {
		config := &tls.Config{RootCAs: c.roots, ServerName: secret.Host, MinVersion: tls.VersionTLS12}
		login, cancel := context.WithDeadline(ctx, end)
		conn, loginErr := database.login(login, remote, config, secret, value)
		cancel()
		if loginErr != nil {
			return vault.ErrUpstream
		}
		err = relayDatabase(client, conn)
	}
	if err != nil {
		// Do not expose server-provided messages, even in the audit log.
		return vault.ErrUpstream
	}
	return nil
}
