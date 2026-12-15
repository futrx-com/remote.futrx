package marketplace

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// distributionFeed holds the independent verification key for binary releases.
type distributionFeed struct{ key []byte }

// NewDistribution binds the catalog and its content-addressed archives to a
// single HTTPS location. The operator supplies a separate trust anchor.
func NewDistribution(base string, key []byte, transport http.RoundTripper) *Client {
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Client{http: client, releases: strings.TrimRight(base, "/") + "/", distribution: &distributionFeed{key: key}}
}

// binaryEntries authenticates the payload before decoding any install inputs.
// Every archive path is derived locally from its signed SHA-256 digest.
func (d *distributionFeed) binaryEntries(ctx context.Context, c *Client) (map[string]service.MarketplaceEntry, error) {
	u, err := url.Parse(c.releases)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("expected an HTTPS marketplace directory")
	}
	if len(d.key) == 0 {
		return nil, fmt.Errorf("missing marketplace distribution public key")
	}
	raw, err := c.read(ctx, c.releases+"catalog.json", 8<<20)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Payload   []byte
		Signature string
	}
	if err = json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if err = verifySignature(envelope.Payload, []byte(envelope.Signature), d.key); err != nil {
		return nil, err
	}
	var index struct {
		Format   string
		Apps     []binaryApp
		Archives []binaryArchive
	}
	if err = json.Unmarshal(envelope.Payload, &index); err != nil {
		return nil, err
	}
	if index.Format != "remote-binaries/v1" {
		return nil, fmt.Errorf("unsupported binary catalog")
	}
	entries, err := selectBinaries(index.Apps, index.Archives, runtime.GOOS+"/"+runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	for _, app := range index.Apps {
		if app.Name == "" || app.Predecessors == nil {
			return nil, fmt.Errorf("missing binary listing fields for %s", app.ID)
		}
		release := entries[app.ID].Latest()
		release.URL = c.releases + release.SHA256 + ".zip"
		entry := service.MarketplaceEntry{Name: app.Name, Description: app.Description}
		seen := map[string]bool{app.Version: true}
		for _, prior := range app.Predecessors {
			if !snapshotVersion.MatchString(prior) || seen[prior] {
				return nil, fmt.Errorf("invalid upgrade history for %s", app.ID)
			}
			seen[prior] = true
			entry.Versions = append(entry.Versions, service.MarketplaceRelease{Version: prior})
		}
		entry.Versions = append(entry.Versions, release)
		entries[app.ID] = entry
	}
	return entries, nil
}
