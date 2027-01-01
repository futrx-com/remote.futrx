package upstream

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"io"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"golang.org/x/crypto/ssh"
)

// sshSession joins the container's SSH connection to one separately
// authenticated connection. The saved signer never serves a signing socket.
type sshSession struct {
	channels <-chan ssh.NewChannel
	signer   ssh.Signer
	host     ssh.PublicKey
}

// acceptSSH allows the verified container to connect as the saved user.
// Derive a separate, stable gateway host identity from the high-entropy
// private key so the gateway never presents the user's key as a host key.
func acceptSSH(client net.Conn, secret vault.Secret, value string) (*sshSession, error) {
	signer, err := ssh.ParsePrivateKey([]byte(value))
	if err != nil {
		return nil, err
	}
	host, _, _, rest, err := ssh.ParseAuthorizedKey([]byte(secret.HostKey))
	if err != nil || len(rest) != 0 {
		return nil, vault.ErrInvalidRequest
	}
	seed, err := hkdf.Key(sha256.New, []byte(value), host.Marshal(), "remote/vault/ssh-gateway/v1", ed25519.SeedSize)
	if err != nil {
		return nil, err
	}
	identity, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seed))
	if err != nil {
		return nil, err
	}
	config := &ssh.ServerConfig{
		NoClientAuth: true,
		NoClientAuthCallback: func(conn ssh.ConnMetadata) (*ssh.Permissions, error) {
			if conn.User() != secret.Username {
				return nil, vault.ErrAccess
			}
			return nil, nil
		},
	}
	config.AddHostKey(identity)
	_, channels, requests, err := ssh.NewServerConn(client, config)
	if err != nil {
		return nil, err
	}
	go ssh.DiscardRequests(requests)
	return &sshSession{channels: channels, signer: signer, host: host}, nil
}

// run pins the upstream host key before the login and allows only session
// channels. SSH clients use these for a shell, exec, Git, rsync and SFTP.
func (s *sshSession) run(client, remote net.Conn, address, username string) error {
	// A server can offer several keys. Negotiate the pinned type so a
	// higher-priority key of another type does not cause a false mismatch.
	algorithms := []string{s.host.Type()}
	switch s.host.Type() {
	case ssh.KeyAlgoRSA:
		algorithms = []string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512}
	case ssh.CertAlgoRSAv01:
		algorithms = []string{ssh.CertAlgoRSASHA256v01, ssh.CertAlgoRSASHA512v01}
	default:
		if !slices.Contains(ssh.SupportedAlgorithms().HostKeys, s.host.Type()) {
			return vault.ErrInvalidRequest
		}
	}
	conn, channels, requests, err := ssh.NewClientConn(remote, address, &ssh.ClientConfig{
		HostKeyAlgorithms: algorithms,
		User:              username,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(s.signer)},
		HostKeyCallback:   ssh.FixedHostKey(s.host),
	})
	if err != nil {
		return err
	}
	server := ssh.NewClient(conn, channels, requests)
	defer server.Close()
	if err := remote.SetDeadline(time.Time{}); err != nil {
		return err
	}
	if err := client.SetDeadline(time.Time{}); err != nil {
		return err
	}
	completed := make(chan struct{}, 16)
	active := 0
	done := make(chan struct{})
	go func() {
		server.Wait()
		close(done)
	}()
	for {
		select {
		case <-done:
			// Give pending output and exit statuses a chance to drain.
			deadline := time.After(time.Second)
			for active > 0 {
				select {
				case <-completed:
					active--
				case <-deadline:
					return nil
				}
			}
			return nil
		case <-completed:
			active--
		case ch, open := <-s.channels:
			if !open {
				return nil
			}
			if ch.ChannelType() != "session" {
				ch.Reject(ssh.Prohibited, "only session channels are supported")
				continue
			}
			if active >= cap(completed) {
				ch.Reject(ssh.ResourceShortage, "too many sessions")
				continue
			}
			active++
			go func() {
				bridgeSSH(server, ch)
				completed <- struct{}{}
			}()
		}
	}
}

// bridgeSSH relays stdin, stdout, stderr and requests separately. EOF on
// stdin leaves the other direction open for command output and exit status.
func bridgeSSH(server *ssh.Client, incoming ssh.NewChannel) {
	up, upstream, err := server.OpenChannel("session", nil)
	if err != nil {
		incoming.Reject(ssh.ConnectionFailed, "session unavailable")
		return
	}
	defer up.Close()
	down, downstream, err := incoming.Accept()
	if err != nil {
		return
	}
	defer down.Close()
	go func() {
		io.Copy(up, down)
		up.CloseWrite()
	}()
	go func() {
		relaySSHRequests(up, downstream, false)
		up.Close()
	}()

	var output sync.WaitGroup
	output.Go(func() { io.Copy(down, up) })
	output.Go(func() { io.Copy(down.Stderr(), up.Stderr()) })
	requestsDone := make(chan struct{})
	go func() {
		relaySSHRequests(down, upstream, true)
		close(requestsDone)
	}()
	output.Wait()
	down.CloseWrite()
	<-requestsDone
}

// relaySSHRequests limits channel requests to normal session operations.
func relaySSHRequests(dst ssh.Channel, requests <-chan *ssh.Request, fromServer bool) {
	for request := range requests {
		allowed := false
		switch request.Type {
		case "exec", "shell", "subsystem", "env", "pty-req", "window-change", "signal", "break":
			allowed = !fromServer
		case "exit-status", "exit-signal", "xon-xoff":
			allowed = fromServer
		}
		ok := false
		if allowed {
			ok, _ = dst.SendRequest(request.Type, request.WantReply, request.Payload)
		}
		if request.WantReply {
			request.Reply(ok, nil)
		}
	}
}
