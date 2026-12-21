// Package marketplace reads Remote's signed binary catalog
// and opens the release archives it lists. It implements the service's
// Marketplace.
package marketplace

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// Client reads the release index under its base URL, caching a verified index
// for a minute.
type Client struct {
	releases string
	http     *http.Client
	key      []byte
	mu       sync.Mutex
	cached   feed
	checked  time.Time
}

// archiveBody cancels a release download that stalls. The release may take
// longer than a minute in total, but a disconnected publisher must not hold
// the package write lock indefinitely.
type archiveBody struct {
	io.ReadCloser
	idle   *time.Timer
	cancel context.CancelFunc
}

var _ service.Marketplace = (*Client)(nil)

// Entries returns the verified index, keyed by application id.
func (c *Client) Entries(ctx context.Context) (map[string]service.MarketplaceEntry, error) {
	current, err := c.feed(ctx)
	if err != nil {
		return nil, err
	}
	return current.entries, current.entriesErr
}

// Blocked returns the verified block list. It does not depend on the rest of
// the index: a payload whose applications are unusable still delivers it.
func (c *Client) Blocked(ctx context.Context) ([]applications.BlockedRelease, error) {
	current, err := c.feed(ctx)
	return current.blocked, err
}

// OpenArchive opens the release body. The caller closes it after the package
// store verifies the streamed bytes against the signed index.
func (c *Client) OpenArchive(ctx context.Context, release service.MarketplaceRelease) (service.MarketplaceArchive, error) {
	if release.Binary == nil || !catalogHash.MatchString(release.SHA256) || release.URL != c.releases+release.SHA256+".zip" {
		return service.MarketplaceArchive{}, fmt.Errorf("invalid distribution archive")
	}
	ctx, cancel := context.WithCancel(ctx)
	idle := time.AfterFunc(time.Minute, cancel)
	resp, err := c.open(ctx, release.URL)
	if err != nil {
		idle.Stop()
		cancel()
		return service.MarketplaceArchive{}, err
	}
	body := &archiveBody{ReadCloser: resp.Body, idle: idle, cancel: cancel}
	return service.MarketplaceArchive{Body: body, ContentLength: resp.ContentLength}, nil
}

// Read reads the download, restarting its idle timer.
func (b *archiveBody) Read(p []byte) (int, error) {
	b.idle.Reset(time.Minute)
	return b.ReadCloser.Read(p)
}

// Close ends the download.
func (b *archiveBody) Close() error {
	b.idle.Stop()
	b.cancel()
	return b.ReadCloser.Close()
}

// feed returns the verified payload, reading it again after a minute.
func (c *Client) feed(ctx context.Context) (feed, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cached.entries != nil && time.Since(c.checked) < time.Minute {
		return c.cached, nil
	}
	current, err := readFeed(ctx, c)
	if err != nil {
		return feed{}, err
	}
	c.cached, c.checked = current, time.Now()
	return current, nil
}

// open sends a GET for url and returns the response when it is 200 OK.
func (c *Client) open(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("marketplace returned %s", resp.Status)
	}
	return resp, nil
}

// read downloads url within a minute, refusing a body over limit bytes.
func (c *Client) read(ctx context.Context, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	resp, err := c.open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("marketplace response too large")
	}
	return data, err
}

// verifySignature authenticates the exact bytes with the selected feed's key.
func verifySignature(data, signature, keyPEM []byte) error {
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return fmt.Errorf("invalid marketplace key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	public, ok := key.(ed25519.PublicKey)
	if err != nil || !ok {
		return fmt.Errorf("invalid marketplace key")
	}
	sig, err := base64.StdEncoding.DecodeString(string(signature))
	if err != nil || !ed25519.Verify(public, data, sig) {
		return fmt.Errorf("marketplace index signature verification failed")
	}
	return nil
}
