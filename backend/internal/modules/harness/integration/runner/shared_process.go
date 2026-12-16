package runner

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// processGroup belongs to one project home. Reuse is bounded by the lifetime
// of its active runs. Different launch environments never share a process.
type processGroup struct {
	mu      sync.Mutex
	servers map[[32]byte]*sharedProcess
}

// sharedProcess owns the process group and the physical stdio pipes.
type sharedProcess struct {
	mu      sync.Mutex
	router  adapter.StreamRouter
	cmd     *exec.Cmd
	input   *stdinWriter
	output  io.ReadCloser
	clients map[uint64]*processClient
	next    uint64
	closed  bool
	done    chan struct{}
}

// processClient connects one Session's input writer to its own event queue.
// No adapter callback or chat persistence runs under the routing lock.
type processClient struct {
	server *sharedProcess
	id     uint64
	inbox  chan []byte
	err    error
}

// connect attaches one protocol to an equivalent launch. The key includes
// the container name, project secrets, CLI options and account directory.
func (g *processGroup) connect(cmd *exec.Cmd, mux adapter.Multiplexer) (*processClient, error) {
	key := sha256.Sum256([]byte(strings.Join(cmd.Args, "\x00") + "\x00" + cmd.Dir + "\x00" + strings.Join(cmd.Env, "\x00")))
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.servers == nil {
		g.servers = make(map[[32]byte]*sharedProcess)
	}
	if server := g.servers[key]; server != nil {
		if client := server.attach(); client != nil {
			return client, nil
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = converseGrace
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = pipe.Close()
		return nil, err
	}
	// Shared stderr may describe a different thread. Only a thread's own
	// structured error can be reported to its caller.
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start project CLI: %w", err)
	}
	server := &sharedProcess{cmd: cmd, input: newStdinWriter(pipe), output: out, router: mux.NewRouter(), clients: make(map[uint64]*processClient), done: make(chan struct{})}
	g.servers[key] = server
	client := server.attach()
	go server.input.run()
	go server.read()
	return client, nil
}

// attach fails on an exited or draining server so a new launch can replace it.
func (s *sharedProcess) attach() *processClient {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.next++
	c := &processClient{server: s, id: s.next, inbox: make(chan []byte, 512)}
	s.clients[c.id] = c
	return c
}

// read drains stdout and fails all remaining sessions on process loss.
// No prompt is replayed automatically. The next request launches a new CLI.
func (s *sharedProcess) read() {
	reader := bufio.NewReaderSize(s.output, 64<<10)
	var failure error
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > maxLineBytes {
			failure = ErrLineTooLong
			break
		}
		if len(bytes.TrimSpace(line)) > 0 {
			s.mu.Lock()
			failure = s.router.Route(0, line, s.send)
			s.mu.Unlock()
			if failure != nil {
				break
			}
		}
		if err != nil {
			if err != io.EOF {
				failure = err
			}
			break
		}
	}
	s.mu.Lock()
	s.shutdown()
	s.mu.Unlock()
	if failure != nil {
		s.kill()
	}
	if err := s.cmd.Wait(); err != nil && failure == nil {
		failure = err
	}
	// A descendant may have survived the CLI's graceful exit.
	s.kill()
	close(s.done)
	s.input.stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, client := range s.clients {
		client.detach(failure)
	}
}

// send delivers a routed line while holding mu. A stalled consumer can
// only exhaust its own bounded queue.
func (s *sharedProcess) send(to uint64, line []byte) {
	if to == 0 {
		s.input.push([][]byte{line}, false)
		return
	}
	if c := s.clients[to]; c != nil {
		select {
		case c.inbox <- line:
		default:
			c.detach(fmt.Errorf("project CLI event queue overflow"))
		}
	}
}

// shutdown stops accepting new clients and bounds the final process exit.
func (s *sharedProcess) shutdown() {
	if s.closed {
		return
	}
	s.closed = true
	s.input.push(nil, true)
	go func() {
		select {
		case <-s.done:
		case <-time.After(converseGrace):
			s.kill()
			_ = s.output.Close()
		}
	}()
}

// kill stops the CLI and any workers still in its process group.
func (s *sharedProcess) kill() { _ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL) }

// Write routes one complete protocol message from this session.
func (c *processClient) Write(line []byte) (int, error) {
	s := c.server
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.clients[c.id] == nil {
		return 0, io.ErrClosedPipe
	}
	if err := s.router.Route(c.id, line, s.send); err != nil {
		c.detach(err)
		return 0, err
	}
	return len(line), nil
}

// Close disconnects this session without signalling a sibling's process.
func (c *processClient) Close() error {
	s := c.server
	s.mu.Lock()
	c.detach(nil)
	draining := s.closed
	s.mu.Unlock()
	// Only the final client waits for the process to flush native state.
	// Never hold the routing lock while the reader is draining stdout.
	if draining {
		<-s.done
	}
	return nil
}

// detach removes one client under the server lock. Channel closure
// publishes the terminal error to the reader after all queued messages.
func (c *processClient) detach(err error) {
	s := c.server
	if s.clients[c.id] == nil {
		return
	}
	delete(s.clients, c.id)
	if cleanup := s.router.Forget(c.id); len(cleanup) > 0 && !s.closed && len(s.clients) > 0 {
		s.input.push(cleanup, false)
	}
	c.err = err
	close(c.inbox)
	if len(s.clients) == 0 {
		s.shutdown()
	}
}
