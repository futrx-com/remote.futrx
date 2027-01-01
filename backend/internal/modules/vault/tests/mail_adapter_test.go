package tests

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/integration/mail"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

type mailLiteral struct{ *bytes.Reader }

func (l mailLiteral) Size() int64 { return l.Reader.Size() }

func TestMailUsesTLSAndBindsTheEnvelope(t *testing.T) {
	cert := httptest.NewTLSServer(nil)
	defer cert.Close()
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	login := vault.Secret{Protocol: "email", Host: "example.com", Port: 993, SMTPPort: 465, Username: "reader@example.com"}
	user := imapmemserver.NewUser(login.Username, secret)
	for _, folder := range []string{"INBOX", "Sent", "Archive", "Trash"} {
		if err := user.Create(folder, nil); err != nil {
			t.Fatal(err)
		}
	}
	raw := []byte("From: reader@example.com\r\nTo: team@example.com\r\nMessage-ID: <test@example.com>\r\nSubject: release\r\n\r\nreview\r\n")
	if _, err := user.Append("INBOX", mailLiteral{bytes.NewReader(raw)}, &imap.AppendOptions{Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	mem := imapmemserver.New()
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapMove: {}}, NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}})
	listener, err := tls.Listen("tcp", "127.0.0.1:0", cert.TLS)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(listener)
	defer srv.Close()
	submissions := make(chan string, 1)
	client := mail.Client{Roots: roots, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		switch addr {
		case "example.com:993":
			return new(net.Dialer).DialContext(ctx, network, listener.Addr().String())
		case "example.com:465":
			a, b := net.Pipe()
			go acceptSubmission(t, tls.Server(b, cert.TLS), submissions)
			return a, nil
		}
		return nil, vault.ErrInvalidAddress
	}}
	list := api.MailRequest{Action: "list", Query: "release"}
	got, err := client.Do(t.Context(), login, secret, list)
	if err != nil || len(got.Messages) != 1 {
		t.Fatalf("inbox: %v", err)
	}
	row := got.Messages[0]
	read := api.MailRequest{Action: "thread", Folder: row.Folder, UID: row.UID, Validity: row.Validity}
	if got, err = client.Do(t.Context(), login, secret, read); err != nil || len(got.Messages) != 1 || !bytes.Equal(got.Messages[0].Raw, raw) {
		t.Fatalf("thread: %v", err)
	}
	single := read
	single.Action = "message"
	if got, err = client.Do(t.Context(), login, secret, single); err != nil || len(got.Messages) != 1 || len(got.Messages[0].Parts) != 1 || !bytes.Contains(got.Messages[0].Parts[0].Data, []byte("review")) {
		t.Fatalf("single message %v, %#v", err, got.Messages)
	}
	read.Validity++
	_, err = client.Do(t.Context(), login, secret, read)
	wantError(t, "changed mailbox", err, api.ErrMailUnavailable)
	send := api.MailRequest{Action: "send", Recipients: []string{"team@example.com"}, Raw: raw}
	result, err := client.Do(t.Context(), login, secret, send)
	if err != nil || !result.Saved {
		t.Fatalf("submission: %v", err)
	}
	if body := <-submissions; strings.Contains(body, secret) || !strings.Contains(body, "review") {
		t.Fatal("unexpected message")
	}
	list.Sent = true
	if got, err = client.Do(t.Context(), login, secret, list); err != nil || len(got.Messages) != 1 {
		t.Fatal("sent copy")
	}
	for _, folder := range []string{"Archive", "Trash"} {
		action := strings.ToLower(folder)
		list.Sent, list.Query = false, ""
		if action == "trash" {
			if _, err := user.Append("INBOX", mailLiteral{bytes.NewReader(raw)}, &imap.AppendOptions{Time: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}
		inbox, err := client.Do(t.Context(), login, secret, list)
		if err != nil || len(inbox.Messages) != 1 {
			t.Fatalf("before %s: %v", action, err)
		}
		target := inbox.Messages[0]
		move := api.MailRequest{Action: action, Folder: "INBOX", UID: target.UID, Validity: target.Validity + 1}
		_, err = client.Do(t.Context(), login, secret, move)
		wantError(t, "obsolete UID validity", err, api.ErrMailUnavailable)
		move.Validity = target.Validity
		if _, err = client.Do(t.Context(), login, secret, move); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		_, err = client.Do(t.Context(), login, secret, move)
		wantError(t, "missing message", err, api.ErrMailUnavailable)
		status, err := user.Status(folder, &imap.StatusOptions{NumMessages: true})
		if err != nil || status.NumMessages == nil || *status.NumMessages != 1 {
			t.Fatalf("expected one message in %s", folder)
		}
	}
	// A single-message read returns text and the MIME index, even when
	// attachments would exceed the conversation preview budget.
	mixed := "From: reader@example.com\r\nSubject: parts\r\nContent-Type: multipart/mixed; boundary=X\r\n\r\n" +
		"--X\r\nContent-Type: multipart/alternative; boundary=Y\r\n\r\n" +
		"--Y\r\nContent-Type: text/plain\r\n\r\nhello\r\n--Y\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<b>hello</b>\r\n--Y--\r\n" +
		"--X\r\nContent-Type: image/png\r\nContent-ID: <cid@example.com>\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: inline; filename=demo.png\r\n\r\n" + strings.Repeat("ABCD", 80000) + "\r\n--X--\r\n"
	if _, err := user.Append("INBOX", mailLiteral{bytes.NewReader([]byte(mixed))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	got, err = client.Do(t.Context(), login, secret, list)
	if err != nil || len(got.Messages) != 1 {
		t.Fatal("missing multipart email")
	}
	single.UID = got.Messages[0].UID
	single.Validity = got.Messages[0].Validity
	got, err = client.Do(t.Context(), login, secret, single)
	if err != nil || len(got.Messages) != 1 {
		t.Fatalf("multipart: %v", err)
	}
	parts := got.Messages[0].Parts
	if len(parts) != 3 || !bytes.Contains(parts[1].Data, []byte("<b>hello</b>")) || parts[1].MediaType != "text/html" || parts[2].Filename != "demo.png" || parts[2].ContentID != "<cid@example.com>" || len(parts[2].Data) > 0 || !got.Messages[0].Unread {
		t.Fatal("invalid MIME index or eager attachment download")
	}
	single.Section = parts[2].Section
	got, err = client.Do(t.Context(), login, secret, single)
	if err != nil || len(got.Messages) != 1 || len(got.Messages[0].Parts) != 1 || len(got.Messages[0].Parts[0].Data) < 320000 || !got.Messages[0].Unread {
		t.Fatalf("file: %v", err)
	}
	single.Section = []int{9}
	_, err = client.Do(t.Context(), login, secret, single)
	wantError(t, "nonexistent MIME part", err, api.ErrMailUnavailable)
	single.Section = parts[2].Section
	single.Validity++
	_, err = client.Do(t.Context(), login, secret, single)
	wantError(t, "reused UID", err, api.ErrMailUnavailable)
	send.Raw = bytes.Replace(raw, []byte("reader@"), []byte("other@"), 1)
	_, err = client.Do(t.Context(), login, secret, send)
	wantError(t, "forged From", err, api.ErrMailUnavailable)
	client.Roots = x509.NewCertPool()
	_, err = client.Do(t.Context(), login, secret, list)
	wantError(t, "untrusted certificate", err, api.ErrMailUnavailable)
}

func acceptSubmission(t *testing.T, conn net.Conn, out chan<- string) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	reader := textproto.NewReader(bufio.NewReader(conn))
	fmt.Fprint(conn, "220 ready\r\n")
	for _, step := range [][2]string{{"EHLO ", "250-mail\r\n250 AUTH PLAIN"}, {"AUTH PLAIN ", "235 ok"}, {"MAIL FROM:<reader@example.com>", "250 ok"}, {"RCPT TO:<team@example.com>", "250 ok"}, {"DATA", "354 go"}} {
		line, err := reader.ReadLine()
		if err != nil || !strings.HasPrefix(line, step[0]) {
			t.Error("wrong SMTP command")
			return
		}
		fmt.Fprint(conn, step[1]+"\r\n")
	}
	msg, err := reader.ReadDotBytes()
	if err != nil {
		t.Error(err)
		return
	}
	out <- string(msg)
	fmt.Fprint(conn, "250 accepted\r\n")
}
