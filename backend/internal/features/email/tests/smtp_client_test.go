package tests

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/integration/smtp"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

// fakeServerBehavior controls how the fake SMTP server responds to AUTH and
// STARTTLS.
type fakeServerBehavior int

const (
	behaviorAuthReject fakeServerBehavior = iota
	behaviorNoGreeting
	behaviorNoSTARTTLS
)

type fakeServerResult struct {
	authPayload  string
	loginUser    string
	loginPass    string
	mailFrom     string
	dataBody     string
	sawStartTLS  bool
	sawAuthAtAll bool
}

func startFakeServer(t *testing.T, behavior fakeServerBehavior) (addr string, results <-chan fakeServerResult) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	out := make(chan fakeServerResult, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		if behavior == behaviorNoGreeting {
			conn.Close()
			return
		}

		var result fakeServerResult
		w := func(s string) { conn.Write([]byte(s)) }
		reader := bufio.NewReader(conn)
		readLine := func() (string, bool) {
			line, err := reader.ReadString('\n')
			if err != nil {
				return "", false
			}
			return strings.TrimRight(line, "\r\n"), true
		}

		w("220 fake.smtp ESMTP\r\n")
		for {
			line, ok := readLine()
			if !ok {
				return
			}
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"):
				switch behavior {
				case behaviorNoSTARTTLS:
					w("250-fake.smtp\r\n250 AUTH PLAIN\r\n")
				default:
					w("250-fake.smtp\r\n250-STARTTLS\r\n250 AUTH PLAIN LOGIN\r\n")
				}
			case upper == "STARTTLS":
				result.sawStartTLS = true
				w("220 go ahead\r\n")
				return // caller test does not exercise the TLS handshake here
			case strings.HasPrefix(upper, "AUTH LOGIN"):
				result.sawAuthAtAll = true
				w("334 VXNlcm5hbWU6\r\n") // "Username:"
				userLine, ok := readLine()
				if !ok {
					return
				}
				userDecoded, _ := base64.StdEncoding.DecodeString(userLine)
				result.loginUser = string(userDecoded)
				w("334 UGFzc3dvcmQ6\r\n") // "Password:"
				passLine, ok := readLine()
				if !ok {
					return
				}
				passDecoded, _ := base64.StdEncoding.DecodeString(passLine)
				result.loginPass = string(passDecoded)
				w("235 2.7.0 Authentication successful\r\n")
			case strings.HasPrefix(upper, "AUTH PLAIN"):
				result.sawAuthAtAll = true
				payload := strings.TrimSpace(line[len("AUTH PLAIN"):])
				if payload == "" {
					w("334 \r\n")
					payload, ok = readLine()
					if !ok {
						return
					}
				}
				decoded, err := base64.StdEncoding.DecodeString(payload)
				if err == nil {
					result.authPayload = string(decoded)
				}
				if behavior == behaviorAuthReject {
					w("535 5.7.8 Authentication failed\r\n")
					continue
				}
				w("235 2.7.0 Authentication successful\r\n")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				result.mailFrom = line
				w("250 OK\r\n")
			case strings.HasPrefix(upper, "RCPT TO:"):
				w("250 OK\r\n")
			case upper == "DATA":
				w("354 Start mail input\r\n")
				var body strings.Builder
				for {
					dataLine, ok := readLine()
					if !ok {
						return
					}
					if dataLine == "." {
						break
					}
					// Undo the client's dot-stuffing and keep the CRLF line
					// endings, so dataBody is exactly the message sent.
					if strings.HasPrefix(dataLine, "..") {
						dataLine = dataLine[1:]
					}
					body.WriteString(dataLine)
					body.WriteString("\r\n")
				}
				result.dataBody = body.String()
				w("250 2.0.0 OK queued\r\n")
			case upper == "QUIT":
				w("221 Bye\r\n")
				out <- result
				return
			default:
				w("500 unrecognized command\r\n")
			}
		}
	}()

	return listener.Addr().String(), out
}

// plainCfg is an authenticated STARTTLS configuration for the fake server at
// addr. The client dials 127.0.0.1, which net/smtp treats as local, so PLAIN
// credentials may be sent without TLS in the tests that switch TLS off.
func plainCfg(addr string) service.SMTPConfiguration {
	return service.SMTPConfiguration{
		Host: "127.0.0.1", Port: fakeServerPort(addr), TLSMode: email.TLSModeSTARTTLS,
		Authentication: email.AuthenticationPlain,
		Username:       "user@example.com", Password: "abcd1234abcd1234",
		FromAddress: "user@example.com",
	}
}

func TestClientVerify(t *testing.T) {
	t.Run("successful auth carries exactly the supplied credentials", func(t *testing.T) {
		addr, results := startFakeServer(t, behaviorNoSTARTTLS)
		client := smtp.New(5 * time.Second)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cfg := plainCfg(addr)
		cfg.TLSMode = email.TLSModeNone
		if err := client.Verify(ctx, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		result := <-results
		want := "\x00user@example.com\x00abcd1234abcd1234"
		if result.authPayload != want {
			t.Errorf("auth payload = %q, want %q", result.authPayload, want)
		}
	})

	t.Run("535 rejection is reported without the password", func(t *testing.T) {
		addr, _ := startFakeServer(t, behaviorAuthReject)
		client := smtp.New(5 * time.Second)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cfg := plainCfg(addr)
		cfg.TLSMode = email.TLSModeNone
		password := cfg.Password
		err := client.Verify(ctx, cfg)
		if err == nil {
			t.Fatal("expected an error")
		}
		if !strings.Contains(err.Error(), "535") {
			t.Errorf("error %q does not mention the server reply", err.Error())
		}
		if strings.Contains(err.Error(), password) {
			t.Errorf("error %q leaks the password", err.Error())
		}
	})

	t.Run("a listener that closes without a greeting fails within the deadline", func(t *testing.T) {
		addr, _ := startFakeServer(t, behaviorNoGreeting)
		client := smtp.New(3 * time.Second)

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		cfg := plainCfg(addr)
		cfg.TLSMode = email.TLSModeNone
		done := make(chan error, 1)
		go func() {
			done <- client.Verify(ctx, cfg)
		}()

		select {
		case err := <-done:
			if err == nil {
				t.Fatal("expected an error")
			}
		case <-time.After(4 * time.Second):
			t.Fatal("Verify did not return within the deadline")
		}
	})

	t.Run("STARTTLS mode fails when the extension is not advertised", func(t *testing.T) {
		addr, _ := startFakeServer(t, behaviorNoSTARTTLS)
		client := smtp.New(5 * time.Second)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cfg := plainCfg(addr) // TLSModeSTARTTLS by default
		err := client.Verify(ctx, cfg)
		if err == nil {
			t.Fatal("expected an error")
		}
		if !strings.Contains(err.Error(), "does not advertise STARTTLS") {
			t.Errorf("err = %v, want a STARTTLS-not-advertised error", err)
		}
	})

	t.Run("no authentication sends no AUTH command", func(t *testing.T) {
		addr, results := startFakeServer(t, behaviorNoSTARTTLS)
		client := smtp.New(5 * time.Second)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cfg := service.SMTPConfiguration{
			Host: "127.0.0.1", Port: fakeServerPort(addr), TLSMode: email.TLSModeNone,
			Authentication: email.AuthenticationNone, FromAddress: "relay@example.com",
		}

		if err := client.Verify(ctx, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		result := <-results
		if result.sawAuthAtAll {
			t.Error("an AUTH command was sent despite AuthenticationNone")
		}
	})

	t.Run("LOGIN responds to the username/password challenges in order", func(t *testing.T) {
		addr, results := startFakeServer(t, behaviorNoSTARTTLS)
		client := smtp.New(5 * time.Second)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cfg := plainCfg(addr)
		cfg.TLSMode = email.TLSModeNone
		cfg.Authentication = email.AuthenticationLogin

		if err := client.Verify(ctx, cfg); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		result := <-results
		if result.loginUser != cfg.Username || result.loginPass != cfg.Password {
			t.Errorf("LOGIN carried user=%q pass=%q, want user=%q pass=%q", result.loginUser, result.loginPass, cfg.Username, cfg.Password)
		}
	})
}

func TestClientSend(t *testing.T) {
	addr, results := startFakeServer(t, behaviorNoSTARTTLS)
	client := smtp.New(5 * time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := plainCfg(addr)
	cfg.TLSMode = email.TLSModeNone
	msg := service.Message{To: "recipient@example.com", Subject: "Test", Body: "hello world"}
	if err := client.Send(ctx, cfg, msg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result := <-results
	wantMailFrom := fmt.Sprintf("MAIL FROM:<%s>", cfg.FromAddress)
	if !strings.EqualFold(result.mailFrom, wantMailFrom) {
		t.Errorf("MAIL FROM = %q, want %q", result.mailFrom, wantMailFrom)
	}
	if !strings.Contains(result.dataBody, "hello world") {
		t.Errorf("data body missing expected content: %q", result.dataBody)
	}
}

// fakeServerPort is the port of the fake server listening at addr.
func fakeServerPort(addr string) uint16 {
	_, port, _ := net.SplitHostPort(addr)
	var p int
	fmt.Sscanf(port, "%d", &p)
	return uint16(p)
}
