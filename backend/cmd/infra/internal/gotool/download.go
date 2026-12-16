package gotool

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

// downloader fetches URLs the way the shell's curl did: following
// redirects, failing on HTTP errors, and retrying transient failures.
type downloader struct {
	// client sends the requests.
	client *http.Client
	// attempts is how many times a transient failure is tried in total.
	attempts int
	// delay separates attempts.
	delay time.Duration
}

const (
	// connectTimeout bounds connecting to a download host (curl
	// --connect-timeout 20).
	connectTimeout = 20 * time.Second
	// downloadAttempts is one try plus curl's --retry 3.
	downloadAttempts = 4
	// retryDelay is curl's --retry-delay 2.
	retryDelay = 2 * time.Second
)

// errTransient marks a failure worth retrying: a network error or an HTTP
// status curl --retry retries.
var errTransient = errors.New("transient download failure")

// newDownloader returns a downloader over client, or over a client with
// curl's connect timeout when client is nil.
func newDownloader(client *http.Client, delay time.Duration) downloader {
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.DialContext = (&net.Dialer{Timeout: connectTimeout}).DialContext
		client = &http.Client{Transport: transport}
	}
	return downloader{client: client, attempts: downloadAttempts, delay: delay}
}

// toFile downloads url into path, replacing it.
func (d downloader) toFile(ctx context.Context, url, path string) error {
	return d.retry(ctx, func() error {
		response, err := d.get(ctx, url)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		file, err := os.Create(path)
		if err != nil {
			return err
		}
		if _, err := io.Copy(file, response.Body); err != nil {
			file.Close()
			return fmt.Errorf("%w: %s: %v", errTransient, url, err)
		}
		return file.Close()
	})
}

// bytes downloads url into memory.
func (d downloader) bytes(ctx context.Context, url string) ([]byte, error) {
	var body []byte
	err := d.retry(ctx, func() error {
		response, err := d.get(ctx, url)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if body, err = io.ReadAll(response.Body); err != nil {
			return fmt.Errorf("%w: %s: %v", errTransient, url, err)
		}
		return nil
	})
	return body, err
}

// get requests url and returns a successful response.
func (d downloader) get(ctx context.Context, url string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := d.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errTransient, err)
	}
	if response.StatusCode < 400 {
		return response, nil
	}
	response.Body.Close()
	failure := fmt.Errorf("download %s: %s", url, response.Status)
	if retriable(response.StatusCode) {
		return nil, fmt.Errorf("%w: %v", errTransient, failure)
	}
	return nil, failure
}

// retry runs attempt until it succeeds, fails permanently, or the attempts
// run out.
func (d downloader) retry(ctx context.Context, attempt func() error) error {
	var err error
	for try := 1; try <= d.attempts; try++ {
		if err = attempt(); err == nil || !errors.Is(err, errTransient) {
			return err
		}
		if try < d.attempts {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d.delay):
			}
		}
	}
	return err
}

// retriable reports whether curl --retry retries an HTTP status.
func retriable(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}
