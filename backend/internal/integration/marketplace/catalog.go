// Package marketplace reads Remote's signed public application release index.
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
	"slices"
	"sync"
	"time"
)

const releases = "https://github.com/futrx-com/remote-applications/releases/download/"

//go:embed index-signing.pub
var publicKey []byte

type Version struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	URL     string `json:"url"`
}
type Entry struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Versions    []Version `json:"versions"`
}

type Client struct {
	mu      sync.Mutex
	entries map[string]Entry
	checked time.Time
}

func open(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("marketplace returned %s", resp.Status)
	}
	return resp, nil
}

func read(ctx context.Context, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	resp, err := open(ctx, url)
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

func decodeIndex(data, signature []byte) (map[string]Entry, error) {
	block, _ := pem.Decode(publicKey)
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	sig, err := base64.StdEncoding.DecodeString(string(signature))
	if err != nil || !ed25519.Verify(key.(ed25519.PublicKey), data, sig) {
		return nil, fmt.Errorf("marketplace index signature verification failed")
	}
	var index struct {
		Schema       int
		Applications map[string]Entry
	}
	if err = json.Unmarshal(data, &index); err != nil {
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

func (c *Client) Entries(ctx context.Context) (map[string]Entry, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries != nil && time.Since(c.checked) < time.Minute {
		return c.entries, nil
	}
	data, err := read(ctx, releases+"index/index.json", 8<<20)
	if err != nil {
		return nil, err
	}
	sig, err := read(ctx, releases+"index/index.json.sig", 1024)
	if err != nil {
		return nil, err
	}
	entries, err := decodeIndex(data, sig)
	if err != nil {
		return nil, err
	}
	c.entries, c.checked = entries, time.Now()
	return entries, nil
}

// The publisher appends versions in release order. Version labels are opaque.
func (e Entry) Latest() Version { return e.Versions[len(e.Versions)-1] }
func (e Entry) Predecessors() []string {
	var versions []string
	for _, v := range e.Versions[:len(e.Versions)-1] {
		versions = append(versions, v.Version)
	}
	return versions
}
func (e Entry) Updates(local string) bool { return slices.Contains(e.Predecessors(), local) }

// OpenArchive opens the release body. The caller closes it after the package
// store verifies the streamed bytes against the signed index.
func (v Version) OpenArchive(ctx context.Context) (*http.Response, error) {
	ctx, cancel := context.WithCancel(ctx)
	idle := time.AfterFunc(time.Minute, cancel)
	resp, err := open(ctx, v.URL)
	if err != nil {
		idle.Stop()
		cancel()
		return nil, err
	}
	resp.Body = &archiveBody{ReadCloser: resp.Body, idle: idle, cancel: cancel}
	return resp, nil
}

// The release may take longer than a minute in total. Cancel stalled reads so
// a disconnected publisher cannot hold the package write lock indefinitely.
type archiveBody struct {
	io.ReadCloser
	idle   *time.Timer
	cancel context.CancelFunc
}

func (b *archiveBody) Read(p []byte) (int, error) {
	b.idle.Reset(time.Minute)
	return b.ReadCloser.Read(p)
}

func (b *archiveBody) Close() error {
	b.idle.Stop()
	b.cancel()
	return b.ReadCloser.Close()
}
