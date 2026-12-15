// Package marketplace reads Remote's signed public application release index
// and opens the release archives it lists. It implements the service's
// Marketplace.
package marketplace

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// Client reads the release index under its base URL, caching a verified index
// for a minute.
type Client struct {
	releases     string
	http         *http.Client
	distribution *distributionFeed
	mu           sync.Mutex
	entries      map[string]service.MarketplaceEntry
	checked      time.Time
}

// archiveBody cancels a release download that stalls. The release may take
// longer than a minute in total, but a disconnected publisher must not hold
// the package write lock indefinitely.
type archiveBody struct {
	io.ReadCloser
	idle   *time.Timer
	cancel context.CancelFunc
}

// publicKey verifies the release index signature.
//
//go:embed index-signing.pub
var publicKey []byte

var _ service.Marketplace = (*Client)(nil)

// New returns a client for the index and releases published under releases,
// such as applications.MarketplaceReleasesURL.
func New(releases string) *Client {
	return &Client{releases: releases, http: http.DefaultClient}
}

// Entries returns the verified index, keyed by application id.
func (c *Client) Entries(ctx context.Context) (map[string]service.MarketplaceEntry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries != nil && time.Since(c.checked) < time.Minute {
		return c.entries, nil
	}
	entries, err := c.fetch(ctx)
	if err != nil {
		return nil, err
	}
	c.entries, c.checked = entries, time.Now()
	return entries, nil
}

// fetch reads exactly the configured catalog, with no fallback on error.
func (c *Client) fetch(ctx context.Context) (map[string]service.MarketplaceEntry, error) {
	if c.distribution != nil {
		return c.distribution.binaryEntries(ctx, c)
	}
	data, err := c.read(ctx, c.releases+"index/index.json", 8<<20)
	if err != nil {
		return nil, err
	}
	sig, err := c.read(ctx, c.releases+"index/index.json.sig", 1024)
	if err != nil {
		return nil, err
	}
	return decodeIndex(data, sig)
}

// OpenArchive opens the release body. The caller closes it after the package
// store verifies the streamed bytes against the signed index.
func (c *Client) OpenArchive(ctx context.Context, release service.MarketplaceRelease) (service.MarketplaceArchive, error) {
	if c.distribution != nil && (release.Binary == nil || !snapshotHash.MatchString(release.SHA256) || release.URL != c.releases+release.SHA256+".zip") {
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

// decodeIndex verifies the index signature and decodes the index, refusing
// an unsupported schema and an application without releases.
func decodeIndex(data, signature []byte) (map[string]service.MarketplaceEntry, error) {
	if err := verifySignature(data, signature, publicKey); err != nil {
		return nil, err
	}
	var index struct {
		Schema       int
		Applications map[string]service.MarketplaceEntry
	}
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, err
	}
	if index.Schema != 1 || index.Applications == nil {
		return nil, fmt.Errorf("unsupported marketplace index")
	}
	for id, entry := range index.Applications {
		if len(entry.Versions) == 0 {
			return nil, fmt.Errorf("no releases for %s", id)
		}
	}
	return index.Applications, nil
}
