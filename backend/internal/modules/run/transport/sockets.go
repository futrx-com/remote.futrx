package transport

import (
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

// Sockets keeps one HTTP listener per host-managed workspace bind mount.
type Sockets struct {
	mu          sync.Mutex
	completions *service.Completions
	uid         int
	live        map[string]*endpoint
}

// endpoint tracks the published inode so cleanup leaves replacements alone.
type endpoint struct {
	server *http.Server
	path   string
	file   os.FileInfo
}

// NewSockets targets the host UID mapped to root inside an unprivileged container.
func NewSockets(c *service.Completions, uid int) *Sockets {
	return &Sockets{completions: c, uid: uid, live: make(map[string]*endpoint)}
}

// Ready publishes a new socket after setup or on host reconciliation.
func (s *Sockets) Ready(id, cwd string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil || id == "" || !filepath.IsAbs(cwd) {
		return
	}
	path := filepath.Join(cwd, run.CLISocketName)
	file, err := os.Lstat(path)
	if current := s.live[id]; current != nil {
		if current.path == path && err == nil && os.SameFile(file, current.file) {
			return
		}
		s.stop(id)
	}
	listener, info, err := publishSocket(path, s.uid)
	if err != nil {
		log.Printf("CLI socket for project %s: %v", id, err)
		return
	}
	h := cli{completions: s.completions, projectID: id}
	server := &http.Server{
		Handler: h.handler(), ReadHeaderTimeout: run.CLIHeaderTimeout,
		ReadTimeout: run.CLIHeaderTimeout, IdleTimeout: run.CLIHeaderTimeout,
		MaxHeaderBytes: 16 << 10,
	}
	s.live[id] = &endpoint{server: server, path: path, file: info}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("serve CLI for project %s: %v", id, err)
		}
	}()
}

// publishSocket sets ownership in a private host directory before exposing the
// socket. Never chmod or chown a path that container code can swap for a link.
func publishSocket(path string, uid int) (*net.UnixListener, os.FileInfo, error) {
	dir, err := os.MkdirTemp(filepath.Dir(filepath.Dir(path)), ".cli-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "s")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: tmp, Net: "unix"})
	if err != nil {
		return nil, nil, err
	}
	listener.SetUnlinkOnClose(false)
	info, err := os.Lstat(tmp)
	if err == nil {
		err = os.Chmod(tmp, 0600)
	}
	if err == nil {
		err = os.Chown(tmp, uid, -1)
	}
	if err == nil {
		// Only a stale socket can be replaced. Link refuses to overwrite a
		// regular file, symlink or a name reclaimed by a concurrent writer.
		if old, e := os.Lstat(path); e == nil && old.Mode()&os.ModeSocket != 0 {
			err = os.Remove(path)
		}
	}
	if err == nil {
		err = os.Link(tmp, path)
	}
	if err != nil {
		listener.Close()
		return nil, nil, err
	}
	return listener, info, nil
}

// Stop disconnects requests before a container stops or changes.
func (s *Sockets) Stop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop(id)
}

// stop closes a listener under the lifecycle lock without waiting for turns.
func (s *Sockets) stop(id string) {
	if e := s.live[id]; e != nil {
		delete(s.live, id)
		e.server.Close()
		if info, err := os.Lstat(e.path); err == nil && os.SameFile(info, e.file) {
			os.Remove(e.path)
		}
	}
}

// Close removes all endpoints and prevents late setup jobs reopening them.
func (s *Sockets) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.live {
		s.stop(id)
	}
	s.live = nil
}
