package sqlitechat

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
)

var errSearchYield = errors.New("search yielded to chat creation")

// The store mutex still serializes writes. Announce creates before waiting on
// it so an indexer can interrupt a long SQLite statement and release the writer.
type searchPriority struct {
	mu        sync.Mutex
	creates   int
	idle      chan struct{}
	interrupt context.CancelCauseFunc
}

func (s *Store) lockChatCreation() {
	p := &s.searchPriority
	p.mu.Lock()
	if p.creates == 0 {
		p.idle = make(chan struct{})
	}
	p.creates++
	if p.interrupt != nil {
		p.interrupt(errSearchYield)
	}
	p.mu.Unlock()
	s.mu.Lock()
}

func (s *Store) unlockChatCreation() {
	p := &s.searchPriority
	p.mu.Lock()
	p.creates--
	if p.creates == 0 {
		close(p.idle)
		p.idle = nil
	}
	p.mu.Unlock()
	s.mu.Unlock()
}

func (s *Store) writeSearch(ctx context.Context, write func(context.Context, *sql.Conn) error) error {
	for ctx.Err() == nil {
		wait, err := s.trySearchWrite(ctx, write)
		if wait == nil {
			return err
		}
		select {
		case <-wait:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return ctx.Err()
}

// A non-nil channel closes when all announced creations have finished.
func (s *Store) trySearchWrite(ctx context.Context, write func(context.Context, *sql.Conn) error) (<-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &s.searchPriority
	p.mu.Lock()
	if idle := p.idle; idle != nil {
		p.mu.Unlock()
		return idle, nil
	}
	attempt, cancel := context.WithCancelCause(ctx)
	p.interrupt = cancel
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.interrupt = nil
		p.mu.Unlock()
		cancel(nil)
	}()

	err := s.searchTransaction(attempt, write)
	if err != nil && context.Cause(attempt) == errSearchYield {
		// The create that interrupted us still needs the store mutex.
		p.mu.Lock()
		idle := p.idle
		p.mu.Unlock()
		return idle, nil
	}
	return nil, err
}

// sql.Tx.Commit runs with a background context. Use one reserved connection
// so SQLite can also interrupt FTS5 work performed by COMMIT.
func (s *Store) searchTransaction(ctx context.Context, write func(context.Context, *sql.Conn) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			// Roll back even when the request was canceled. If SQLite already
			// rolled back or cleanup failed, discard the connection.
			if _, err := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK"); err != nil {
				conn.Raw(func(any) error { return driver.ErrBadConn })
			}
		}
	}()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	if err = write(ctx, conn); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	committed = err == nil
	return err
}
