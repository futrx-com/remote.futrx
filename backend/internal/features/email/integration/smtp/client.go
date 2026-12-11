package smtp

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	netsmtp "net/smtp"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

// DialTCP opens a plaintext TCP connection to addr.
type DialTCP func(ctx context.Context, addr string) (net.Conn, error)

// DialTLS opens a TLS connection to addr, verifying the certificate per
// config.
type DialTLS func(ctx context.Context, addr string, config *tls.Config) (net.Conn, error)

var _ service.Sender = (*Client)(nil)

// Client speaks generic SMTP: a TCP or implicit-TLS connection, an optional
// STARTTLS upgrade, and PLAIN, LOGIN, or no authentication, entirely as
// selected per call by the caller-supplied SMTP configuration. It owns no
// provider policy; it only uses the email service's configuration and
// message types.
type Client struct {
	dialTCP   DialTCP
	dialTLS   DialTLS
	timeout   time.Duration
	localName string
}

// New builds a Client that dials over the real network, capping every
// operation at timeout.
func New(timeout time.Duration) *Client {
	dialer := &net.Dialer{}
	return &Client{
		dialTCP: func(ctx context.Context, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp", addr)
		},
		dialTLS: func(ctx context.Context, addr string, config *tls.Config) (net.Conn, error) {
			d := tls.Dialer{Config: config}
			return d.DialContext(ctx, "tcp", addr)
		},
		timeout:   timeout,
		localName: "localhost",
	}
}

// connect dials cfg's server over plaintext TCP or implicit TLS, upgrades
// with STARTTLS when the mode requires it, and greets the server. It returns
// the raw connection alongside the SMTP client so the caller can close both.
func (c *Client) connect(ctx context.Context, cfg service.SMTPConfiguration) (net.Conn, *netsmtp.Client, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port)))

	deadline := time.Now().Add(c.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	dialCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	var conn net.Conn
	var err error
	if cfg.TLSMode == email.TLSModeImplicit {
		conn, err = c.dialTLS(dialCtx, addr, &tls.Config{ServerName: cfg.Host})
	} else {
		conn, err = c.dialTCP(dialCtx, addr)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("smtp: dial: %w", err)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("smtp: set deadline: %w", err)
	}

	client, err := netsmtp.NewClient(conn, cfg.Host)
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("smtp: new client: %w", err)
	}
	if err := client.Hello(c.localName); err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("smtp: hello: %w", err)
	}

	if cfg.TLSMode == email.TLSModeSTARTTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			conn.Close()
			return nil, nil, fmt.Errorf("smtp: starttls: %w", email.ErrSTARTTLSNotAdvertised)
		}
		if err := client.StartTLS(&tls.Config{ServerName: cfg.Host}); err != nil {
			conn.Close()
			return nil, nil, fmt.Errorf("smtp: starttls: %w", err)
		}
	}

	return conn, client, nil
}

// authenticate logs in with the mechanism cfg selects, or does nothing for
// AuthenticationNone.
func (c *Client) authenticate(client *netsmtp.Client, cfg service.SMTPConfiguration) error {
	switch cfg.Authentication {
	case email.AuthenticationNone:
		return nil
	case email.AuthenticationPlain:
		return client.Auth(netsmtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host))
	case email.AuthenticationLogin:
		return client.Auth(loginAuth{username: cfg.Username, password: cfg.Password})
	default:
		return fmt.Errorf("smtp: unsupported authentication mode %q", cfg.Authentication)
	}
}

// Verify performs a real connection and login against the server without
// sending mail. A rejection surfaces as the server's own reply text; the
// password itself never appears in a returned error.
func (c *Client) Verify(ctx context.Context, cfg service.SMTPConfiguration) error {
	conn, client, err := c.connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := c.authenticate(client, cfg); err != nil {
		return fmt.Errorf("smtp: auth: %w", err)
	}
	return client.Quit()
}

// Send authenticates (when configured) and delivers msg using cfg's From
// address as the envelope and header sender.
func (c *Client) Send(ctx context.Context, cfg service.SMTPConfiguration, msg service.Message) error {
	conn, client, err := c.connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := c.authenticate(client, cfg); err != nil {
		return fmt.Errorf("smtp: auth: %w", err)
	}

	raw, err := buildRFC5322(Message{
		From:     cfg.FromAddress,
		To:       msg.To,
		Subject:  msg.Subject,
		Body:     msg.Body,
		HTMLBody: msg.HTMLBody,
	})
	if err != nil {
		return err
	}

	if err := client.Mail(cfg.FromAddress); err != nil {
		return fmt.Errorf("smtp: mail from: %w", err)
	}
	if err := client.Rcpt(msg.To); err != nil {
		return fmt.Errorf("smtp: rcpt to: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp: data: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		w.Close()
		return fmt.Errorf("smtp: write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp: close data: %w", err)
	}
	return client.Quit()
}
