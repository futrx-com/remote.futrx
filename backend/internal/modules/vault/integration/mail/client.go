// Package mail authenticates SMTP and IMAP operations on the Remote host.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Client uses the same restricted network dialer as the HTTP gateway.
type Client struct {
	DialContext func(context.Context, string, string) (net.Conn, error)
	Roots       *x509.CertPool
}

// limitedConnection caps the total server response before the protocol
// parser reads any untrusted lengths. This includes the greeting and headers.
type limitedConnection struct {
	net.Conn
	input io.Reader
}

// Read reads only up to the session budget.
func (c *limitedConnection) Read(buf []byte) (int, error) { return c.input.Read(buf) }

// Do limits one operation, including IMAP cleanup after SMTP acceptance.
func (c *Client) Do(ctx context.Context, s vault.Secret, value string, in api.MailRequest) (api.MailResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	var result api.MailResult
	switch in.Action {
	case "send":
		if s.Protocol != "email" && s.Protocol != "smtp" || !validEnvelope(s.Username, in) {
			return result, api.ErrMailUnavailable
		}
		if err := c.submit(ctx, s, value, in); err != nil {
			return result, api.ErrMailUnavailable
		}
		if s.Protocol == "email" {
			// A failed copy is not a failed send. Do not retry SMTP.
			_ = c.session(ctx, s, value, func(box *mailbox) error {
				box.discoverFolders()
				result.Saved = box.appendSent(in.Raw)
				return nil
			})
		}
	case "list", "thread", "message", "archive", "trash":
		if s.Protocol != "email" && s.Protocol != "imap" || len(in.Query) > 500 || strings.ContainsAny(in.Query, "\r\n\x00") {
			return result, api.ErrMailUnavailable
		}
		err := c.session(ctx, s, value, func(box *mailbox) error {
			var err error
			switch in.Action {
			case "archive", "trash":
				box.discoverFolders()
				return box.move(in)
			case "message":
				if in.Folder != "INBOX" {
					box.discoverFolders()
				}
				result.Messages, err = box.message(in)
			case "thread":
				box.discoverFolders()
				result.Messages, err = box.thread(in)
			case "list":
				if in.Sent || in.Query != "" {
					box.discoverFolders()
				}
				result.Messages, err = box.list(in)
			}
			return err
		})
		if err != nil {
			return api.MailResult{}, api.ErrMailUnavailable
		}
	default:
		return result, api.ErrMailUnavailable
	}
	return result, nil
}

// connect completes verified implicit TLS before either protocol gets a login.
func (c *Client) connect(ctx context.Context, host string, port int) (*tls.Conn, error) {
	conn, err := c.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	secured := tls.Client(conn, &tls.Config{ServerName: host, RootCAs: c.Roots, MinVersion: tls.VersionTLS12})
	if err := secured.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return secured, nil
}

// validEnvelope checks the logged-in sender and limits the submission.
func validEnvelope(sender string, in api.MailRequest) bool {
	if len(in.Raw) > 512<<10 || len(in.Recipients) == 0 || len(in.Recipients) > 20 {
		return false
	}
	msg, err := mail.ReadMessage(bytes.NewReader(in.Raw))
	if err != nil || len(msg.Header["From"]) != 1 {
		return false
	}
	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil || from.Address != sender {
		return false
	}
	for _, recipient := range in.Recipients {
		addr, err := mail.ParseAddress(recipient)
		if err != nil || addr.Address != recipient || len(recipient) > 320 || strings.ContainsAny(recipient, "\r\n\x00 <>") {
			return false
		}
	}
	return true
}

// submit reports success only once the server accepts the complete message.
func (c *Client) submit(ctx context.Context, s vault.Secret, value string, in api.MailRequest) error {
	port := s.Port
	if s.Protocol == "email" {
		port = s.SMTPPort
	}
	conn, err := c.connect(ctx, s.Host, port)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.Auth(smtp.PlainAuth("", s.Username, value, s.Host)); err != nil {
		return err
	}
	if err := client.Mail(s.Username); err != nil {
		return err
	}
	for _, addr := range in.Recipients {
		if err := client.Rcpt(addr); err != nil {
			return err
		}
	}
	body, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := body.Write(in.Raw); err != nil {
		return err
	}
	return body.Close()
}

// session gives one operation an authenticated IMAP session.
func (c *Client) session(ctx context.Context, s vault.Secret, value string, run func(*mailbox) error) error {
	conn, err := c.connect(ctx, s.Host, s.Port)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	client := imapclient.New(&limitedConnection{Conn: conn, input: io.LimitReader(conn, 16<<20)}, nil)
	defer client.Close()
	if err := client.Login(s.Username, value).Wait(); err != nil {
		return err
	}
	box := mailbox{Client: client}
	return run(&box)
}
