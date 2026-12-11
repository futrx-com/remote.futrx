package tests

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/integration/smtp"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

func TestBuild(t *testing.T) {
	cases := []struct {
		name    string
		msg     smtp.Message
		wantErr bool
	}{
		{
			name: "ascii subject is not encoded",
			msg:  smtp.Message{From: "sender@example.com", To: "to@example.com", Subject: "Test email", Body: "hello"},
		},
		{
			name: "non-ascii subject is RFC 2047 encoded",
			msg:  smtp.Message{From: "sender@example.com", To: "to@example.com", Subject: "café", Body: "hello"},
		},
		{
			name:    "To with a line break is rejected",
			msg:     smtp.Message{From: "sender@example.com", To: "to@example.com\r\nBcc: evil@example.com", Subject: "x", Body: "hello"},
			wantErr: true,
		},
		{
			name:    "empty From is rejected",
			msg:     smtp.Message{From: "", To: "to@example.com", Subject: "x", Body: "hello"},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := sendThroughFakeServer(t, tc.msg)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got none")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !strings.Contains(out, "\r\n\r\n") {
				t.Errorf("output missing header/body CRLF separator: %q", out)
			}

			switch tc.name {
			case "ascii subject is not encoded":
				if !strings.Contains(out, "Subject: Test email\r\n") {
					t.Errorf("expected raw ascii subject, got: %q", out)
				}
			case "non-ascii subject is RFC 2047 encoded":
				if !strings.Contains(out, "=?utf-8?") {
					t.Errorf("expected an RFC 2047 encoded-word, got: %q", out)
				}
				if strings.Contains(out, "café") {
					t.Errorf("expected the raw non-ascii runes to be absent, got: %q", out)
				}
			}
		})
	}
}

func TestBuildPlainTextOnly(t *testing.T) {
	msg := smtp.Message{From: "a@b.com", To: "c@d.com", Subject: "hi", Body: "plain"}
	out, err := sendThroughFakeServer(t, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "Content-Type: text/plain") {
		t.Error("expected text/plain content type for plain-text-only message")
	}
	if strings.Contains(out, "multipart/alternative") {
		t.Error("plain-text-only message should not be multipart")
	}
}

func TestBuildMultipart(t *testing.T) {
	msg := smtp.Message{
		From:     "sender@example.com",
		To:       "to@example.com",
		Subject:  "Test",
		Body:     "plain text body",
		HTMLBody: "<html><body><h1>Hello</h1></body></html>",
	}
	out, err := sendThroughFakeServer(t, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(out, "multipart/alternative") {
		t.Error("expected multipart/alternative content type")
	}
	if !strings.Contains(out, "Content-Type: text/plain") {
		t.Error("expected text/plain part")
	}
	if !strings.Contains(out, "Content-Type: text/html") {
		t.Error("expected text/html part")
	}
	if !strings.Contains(out, "plain text body") {
		t.Error("expected plain text body in output")
	}
	if !strings.Contains(out, "<html><body><h1>Hello</h1></body></html>") {
		t.Error("expected HTML body in output")
	}
	// Verify boundary appears at least 3 times (open, between, close)
	boundary := ""
	for _, line := range strings.Split(out, "\r\n") {
		if strings.HasPrefix(line, "Content-Type: multipart/alternative; boundary=") {
			boundary = strings.Trim(strings.TrimPrefix(line, "Content-Type: multipart/alternative; boundary="), "\"")
			break
		}
	}
	if boundary == "" {
		t.Fatal("could not extract boundary from Content-Type header")
	}
	if count := strings.Count(out, boundary); count < 3 {
		t.Errorf("expected boundary %q at least 3 times, got %d", boundary, count)
	}
}

func TestBuildEmbedsLogoInline(t *testing.T) {
	msg := smtp.Message{
		From:     "sender@example.com",
		To:       "to@example.com",
		Subject:  "Test",
		Body:     "plain text body",
		HTMLBody: `<img src="cid:` + email.LogoContentID + `">`,
	}
	out, err := sendThroughFakeServer(t, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(out, "Content-Type: multipart/related") {
		t.Error("expected an outer multipart/related envelope")
	}
	wantContentID := "Content-ID: <" + email.LogoContentID + ">"
	if !strings.Contains(out, wantContentID) {
		t.Errorf("expected %q, got: %q", wantContentID, out)
	}
	if !strings.Contains(out, "Content-Type: image/png") {
		t.Error("expected an image/png part for the embedded logo")
	}
	if !strings.Contains(out, "Content-Disposition: inline") {
		t.Error("expected the logo part to be marked inline, not an attachment")
	}
	if !strings.Contains(out, `src="cid:`+email.LogoContentID+`"`) {
		t.Error("expected the HTML part to reference the logo by cid:")
	}

	// The embedded bytes must round-trip: extract everything between the
	// blank line after the image headers and the next boundary, strip the
	// CRLF line wraps, and decode.
	afterHeaders := out[strings.Index(out, wantContentID):]
	afterHeaders = afterHeaders[strings.Index(afterHeaders, "\r\n\r\n")+4:]
	boundaryEnd := strings.Index(afterHeaders, "\r\n--")
	if boundaryEnd == -1 {
		t.Fatal("could not find the end of the embedded image part")
	}
	encoded := strings.ReplaceAll(afterHeaders[:boundaryEnd], "\r\n", "")
	logo, err := os.ReadFile(filepath.Join("..", "integration", "smtp", "logo.png"))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("embedded image is not valid base64: %v", err)
	}
	if len(decoded) != len(logo) {
		t.Errorf("decoded embedded image is %d bytes, want %d", len(decoded), len(logo))
	}
}

// sendThroughFakeServer sends msg through the real SMTP client to a fake
// server and returns exactly the message bytes the server received.
func sendThroughFakeServer(t *testing.T, msg smtp.Message) (string, error) {
	t.Helper()
	addr, results := startFakeServer(t, behaviorNoSTARTTLS)
	cfg := service.SMTPConfiguration{
		Host: "127.0.0.1", Port: fakeServerPort(addr), TLSMode: email.TLSModeNone,
		Authentication: email.AuthenticationNone, FromAddress: msg.From,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := smtp.New(5*time.Second).Send(ctx, cfg, service.Message{
		To: msg.To, Subject: msg.Subject, Body: msg.Body, HTMLBody: msg.HTMLBody,
	})
	if err != nil {
		return "", err
	}
	return (<-results).dataBody, nil
}
