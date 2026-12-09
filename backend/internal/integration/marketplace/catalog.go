// Package marketplace reads Remote's signed public application release index.
package marketplace

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/config/constants"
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

func read(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("marketplace returned %s", resp.Status)
	}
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
func (v Version) Archive(ctx context.Context) ([]byte, error) {
	data, err := read(ctx, v.URL, constants.MaxApplicationPackageArchiveBytes)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != v.SHA256 {
		return nil, fmt.Errorf("marketplace archive checksum verification failed")
	}
	return data, nil
}
