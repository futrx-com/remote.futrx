package marketplace

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"runtime"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

//go:embed index-signing.pub
var distributionKey []byte

// New shares the production catalog and trust anchor between Core and the host migration.
func New() *Client {
	return NewDistribution(applications.MarketplaceBaseURL, distributionKey, nil)
}

// NewDistribution allows offline rehearsals with a test transport and key.
func NewDistribution(base string, key []byte, transport http.RoundTripper) *Client {
	client := &http.Client{Transport: transport, CheckRedirect: checkRedirect}
	return &Client{http: client, releases: strings.TrimRight(base, "/") + "/", key: key}
}

// The public endpoint redirects to a GitHub release. GitHub then issues
// a temporary signed URL for the asset. Never follow further redirects.
func checkRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return http.ErrUseLastResponse
	}
	switch len(via) {
	case 1:
		const prefix = "/futrx-com/remote-applications/releases/download/"
		if u.Host == "github.com" && strings.HasPrefix(u.Path, prefix) &&
			path.Clean(u.Path) == u.EscapedPath() && path.Base(u.Path) == path.Base(via[0].URL.Path) {
			return nil
		}
	case 2:
		if u.Host == "release-assets.githubusercontent.com" && via[1].URL.Host == "github.com" {
			return nil
		}
	}
	return http.ErrUseLastResponse
}

// binaryEntries authenticates the payload before decoding any install inputs.
// Every archive path is derived locally from its signed SHA-256 digest.
func binaryEntries(ctx context.Context, c *Client) (map[string]service.MarketplaceEntry, error) {
	u, err := url.Parse(c.releases)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("expected an HTTPS marketplace directory")
	}
	if len(c.key) == 0 {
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
	if err = verifySignature(envelope.Payload, []byte(envelope.Signature), c.key); err != nil {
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
