package tests

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"golang.org/x/crypto/ssh"
)

func sshKeys(t *testing.T) (ssh.Signer, string) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))
}

func sshEndpoint(t *testing.T, value string, host, user ssh.Signer, username string, wrongPin bool) (*ssh.Client, <-chan error, func()) {
	t.Helper()
	pin := host
	if wrongPin {
		pin, _ = sshKeys(t)
	}
	dest := vault.Secret{Protocol: "ssh", Host: "example.com", Port: 2222, Username: "deploy", HostKey: string(ssh.MarshalAuthorizedKey(pin.PublicKey()))}
	client, server, _, result, cancel := streamAdapter(t, dest, value)
	config := &ssh.ServerConfig{PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if wrongPin || meta.User() != "deploy" || !bytes.Equal(key.Marshal(), user.PublicKey().Marshal()) {
			t.Error("unexpected SSH login")
			return nil, vault.ErrAccess
		}
		return nil, nil
	}}
	// Real hosts often offer a preferred key of a different type.
	extra, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ssh.NewSignerFromKey(extra)
	if err != nil {
		t.Fatal(err)
	}
	config.AddHostKey(second)
	config.AddHostKey(host)
	go func() {
		conn, channels, requests, err := ssh.NewServerConn(server, config)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		for next := range channels {
			ch, reqs, err := next.Accept()
			if err != nil {
				return
			}
			for req := range reqs {
				if req.Type != "exec" && req.Type != "subsystem" {
					req.Reply(false, nil)
					continue
				}
				req.Reply(true, nil)
				io.Copy(ch, ch)
				io.WriteString(ch.Stderr(), "finished")
				ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				ch.Close()
				break
			}
		}
	}()
	cfg := &ssh.ClientConfig{User: username, HostKeyCallback: func(_ string, _ net.Addr, pub ssh.PublicKey) error {
		if bytes.Equal(pub.Marshal(), user.PublicKey().Marshal()) || bytes.Equal(pub.Marshal(), host.PublicKey().Marshal()) {
			return errors.New("gateway identity not separate")
		}
		return nil
	}}
	conn, channels, requests, err := ssh.NewClientConn(client, client.RemoteAddr().String(), cfg)
	if err != nil {
		if username == "deploy" {
			t.Fatal(err)
		}
		return nil, result, cancel
	}
	tool := ssh.NewClient(conn, channels, requests)
	t.Cleanup(func() { tool.Close() })
	return tool, result, cancel
}

func TestSSHAdapterPinsHostAndUsesSavedKeyForSessionChannels(t *testing.T) {
	host, _ := sshKeys(t)
	user, value := sshKeys(t)
	client, done, cancel := sshEndpoint(t, value, host, user, "deploy", false)
	if _, _, err := client.OpenChannel("direct-tcpip", nil); err == nil {
		t.Fatal("port forwarding allowed")
	}
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	input := bytes.Repeat([]byte("binary\x00data"), 8192)
	session.Stdin = bytes.NewReader(input)
	var output, status bytes.Buffer
	session.Stdout, session.Stderr = &output, &status
	if err := session.Run("example"); err != nil || !bytes.Equal(input, output.Bytes()) || status.String() != "finished" {
		t.Fatalf("exec returned %d bytes and %q, err=%v", output.Len(), status.String(), err)
	}

	ch, requests, err := client.OpenChannel("session", nil)
	if err != nil {
		t.Fatal(err)
	}
	go ssh.DiscardRequests(requests)
	if ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"sftp"})); err != nil || !ok {
		t.Fatalf("subsystem failed: %v", err)
	}
	if _, err := ch.Write(input); err != nil {
		t.Fatal(err)
	}
	ch.CloseWrite()
	if data, err := io.ReadAll(ch); err != nil || !bytes.Equal(input, data) {
		t.Fatalf("subsystem returned %d bytes, err=%v", len(data), err)
	}
	ch.Close()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("revocation left SSH session open")
	}
	if _, err := client.NewSession(); err == nil {
		t.Fatal("SSH accepted a session after revocation")
	}
}

func TestSSHAdapterRefusesWrongUserAndChangedHost(t *testing.T) {
	host, _ := sshKeys(t)
	user, value := sshKeys(t)
	client, done, _ := sshEndpoint(t, value, host, user, "another", false)
	if client != nil || !errors.Is(<-done, vault.ErrInvalidRequest) {
		t.Fatal("wrong user accepted")
	}
	client, done, _ = sshEndpoint(t, value, host, user, "deploy", true)
	if _, err := client.NewSession(); err == nil || !errors.Is(<-done, vault.ErrUpstream) {
		t.Fatal("changed host pin accepted")
	}
}
