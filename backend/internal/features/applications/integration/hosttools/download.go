package hosttools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// Downloader fetches host tool artifacts over HTTP. Its deadline covers
// headers and resets whenever body bytes arrive: unlike a total transfer
// deadline, it allows a large download that is making progress.
type Downloader struct {
	client *http.Client
	idle   time.Duration
}

// downloadBody is a download in progress. It resets the idle deadline on every
// read and reports progress to the install output.
type downloadBody struct {
	io.ReadCloser
	ctx             context.Context
	timer           *time.Timer
	idle            time.Duration
	closeAttempt    func()
	total, received int64
	lastReport      time.Time
	output          io.Writer
}

var _ Fetcher = (*Downloader)(nil)

// NewDownloader returns a Downloader that sends requests through client and
// stops one whose connection made no progress for idle.
func NewDownloader(client *http.Client, idle time.Duration) *Downloader {
	return &Downloader{client: client, idle: idle}
}

// Fetch starts downloading rawURL. A stalled attempt is not retried: only the
// user retries an installation.
func (d *Downloader) Fetch(parent context.Context, rawURL string) (io.ReadCloser, error) {
	idle := d.idle
	ctx, cancel := context.WithCancelCause(parent)
	stalled := fmt.Errorf("download connection stalled for %s; retry the installation to try again", idle)
	timer := time.AfterFunc(idle, func() { cancel(stalled) })
	closeAttempt := func() { timer.Stop(); cancel(nil) }
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		closeAttempt()
		return nil, err
	}
	response, err := d.client.Do(request)
	if err != nil {
		if errors.Is(context.Cause(ctx), stalled) {
			err = stalled
		}
		closeAttempt()
		return nil, fmt.Errorf("download %s: %w", rawURL, err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		closeAttempt()
		return nil, fmt.Errorf("download %s: HTTP %d", rawURL, response.StatusCode)
	}
	timer.Reset(idle)
	return &downloadBody{ReadCloser: response.Body, ctx: ctx, timer: timer, idle: idle, closeAttempt: closeAttempt,
		total: response.ContentLength, output: service.InstallOutput(parent)}, nil
}

// Read reads the body, resetting the idle deadline and reporting progress at
// most once a second.
func (b *downloadBody) Read(data []byte) (int, error) {
	n, err := b.ReadCloser.Read(data)
	if n > 0 {
		b.timer.Reset(b.idle)
		b.received += int64(n)
		if time.Since(b.lastReport) >= time.Second || err == io.EOF || b.received == b.total {
			if b.total > 0 {
				fmt.Fprintf(b.output, "Downloaded %.1f / %.1f MB\n", float64(b.received)/1e6, float64(b.total)/1e6)
			} else {
				fmt.Fprintf(b.output, "Downloaded %.1f MB\n", float64(b.received)/1e6)
			}
			b.lastReport = time.Now()
		}
	}
	if err == io.EOF {
		b.timer.Stop()
	}
	if err != nil && context.Cause(b.ctx) != nil {
		err = context.Cause(b.ctx)
	}
	return n, err
}

// Close ends the attempt and closes the response body.
func (b *downloadBody) Close() error {
	b.closeAttempt()
	return b.ReadCloser.Close()
}
