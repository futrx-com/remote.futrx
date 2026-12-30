package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"app/internal/core/live"
	"app/internal/core/problem"
)

const (
	beatEvery = 25 * time.Second // Proxies close what is silent for a minute, and both sides notice when the other is gone.
	silence   = 70 * time.Second
	patience  = 10 * time.Second // For one message to a phone with a weak signal.
	maxOpen   = 200
)

var errGone = errors.New("the other side is gone")

// connections are the requests that stay open: streams and sockets.
type connections struct {
	mu     sync.Mutex
	open   map[*connection]bool
	closed bool
	wait   sync.WaitGroup
}

type connection struct {
	ctx  context.Context
	end  context.CancelFunc
	work sync.WaitGroup // Everything that may still write.
}

func (c *connections) add(r *http.Request) (*connection, func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || len(c.open) >= maxOpen {
		return nil, nil, problem.Unavailable("The app is busy or restarting. It connects again by itself.")
	}
	ctx, end := context.WithCancel(r.Context())
	added := &connection{ctx: ctx, end: end}
	if c.open == nil {
		c.open = map[*connection]bool{}
	}
	c.open[added] = true
	c.wait.Add(1)
	return added, func() {
		end()
		added.work.Wait()
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.open, added)
		c.wait.Done()
	}, nil
}

// CloseLive ends all streams and sockets and refuses new ones. The web server would wait for them forever.
func (rt *Routes) CloseLive() {
	rt.live.mu.Lock()
	rt.live.closed = true
	for connection := range rt.live.open {
		connection.end()
	}
	rt.live.mu.Unlock()
	rt.live.wait.Wait()
}

func (c *connection) beat(send func() error) {
	c.work.Go(func() {
		ticker := time.NewTicker(beatEvery)
		defer ticker.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				if send() != nil {
					c.end()
					return
				}
			}
		}
	})
}

// pass sends on what a topic says until one side stops.
func (c *connection) pass(messages <-chan any, send func(any) error) error {
	for {
		select {
		case <-c.ctx.Done():
			return errGone
		case message, ok := <-messages:
			if !ok {
				return live.ErrBehind
			}
			if err := send(message); err != nil {
				return err
			}
		}
	}
}

// refusal is an error that trying again won't solve. Others are logged, unless the connection just ended.
func (c *connection) refusal(r *http.Request, err error) *problem.Problem {
	var known *problem.Problem
	if errors.As(err, &known) && known.Status < http.StatusInternalServerError {
		return known
	}
	if known == nil && c.ctx.Err() == nil && !errors.Is(err, errGone) && !errors.Is(err, live.ErrBehind) {
		slog.Error("live connection failed", "path", r.URL.Path, "error", err)
	}
	return nil
}
