package tests

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/marketplace"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// marketIndexServer serves index.json and its signature under /index/ and
// one archive at /archive, counting the index downloads.
type marketIndexServer struct {
	index, signature string
	status           int
	downloads        atomic.Int32
}

// ServeHTTP answers the index, its signature, and the archive.
func (m *marketIndexServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m.status != 0 {
		w.WriteHeader(m.status)
		return
	}
	switch r.URL.Path {
	case "/index/index.json":
		m.downloads.Add(1)
		_, _ = io.WriteString(w, m.index)
	case "/index/index.json.sig":
		_, _ = io.WriteString(w, m.signature)
	case "/archive":
		_, _ = io.WriteString(w, "zip bytes")
	default:
		http.NotFound(w, r)
	}
}

// marketClient serves server and returns a client for it.
func marketClient(t *testing.T, server *marketIndexServer) (*marketplace.Client, string) {
	t.Helper()
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	return marketplace.New(httpServer.URL + "/"), httpServer.URL
}

// An index whose signature does not verify against the embedded key is never
// trusted, whatever it lists.
func TestUnsignedIndexRefused(t *testing.T) {
	server := &marketIndexServer{
		index:     `{"schema":1,"applications":{}}`,
		signature: base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize)),
	}
	client, _ := marketClient(t, server)
	if _, err := client.Entries(context.Background()); err == nil || !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("unsigned index accepted: %v", err)
	}
	server.signature = "not base64"
	if _, err := client.Entries(context.Background()); err == nil {
		t.Fatal("malformed signature accepted")
	}
}

func TestReleaseOrderUsesPublishedHistory(t *testing.T) {
	entry := service.MarketplaceEntry{Versions: []service.MarketplaceRelease{{Version: "9"}, {Version: "10"}, {Version: "stable"}}}
	if !entry.Updates("9") || !entry.Updates("10") || entry.Updates("stable") || entry.Updates("custom") {
		t.Fatal("unexpected release ordering")
	}
	if entry.Latest().Version != "stable" {
		t.Fatalf("latest = %q, want the last published release", entry.Latest().Version)
	}
	if got := entry.Predecessors(); len(got) != 2 || got[0] != "9" || got[1] != "10" {
		t.Fatalf("predecessors = %v", got)
	}
}

func TestOpenArchiveRefusesFailedRequest(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	if _, err := marketplace.New(server.URL+"/").OpenArchive(context.Background(), service.MarketplaceRelease{URL: server.URL}); err == nil {
		t.Fatal("failed download accepted")
	}
	if _, err := marketplace.New("").OpenArchive(context.Background(), service.MarketplaceRelease{URL: "://bad"}); err == nil {
		t.Fatal("malformed release URL accepted")
	}
}

// A release archive streams its body and its length, and closing it ends the
// download.
func TestMarketplaceOpenArchiveStreamsTheRelease(t *testing.T) {
	server := &marketIndexServer{}
	client, base := marketClient(t, server)
	archive, err := client.OpenArchive(context.Background(), service.MarketplaceRelease{URL: base + "/archive"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(archive.Body)
	if err != nil || string(data) != "zip bytes" || archive.ContentLength != int64(len("zip bytes")) {
		t.Fatalf("archive = %q (%d), %v", data, archive.ContentLength, err)
	}
	if err := archive.Body.Close(); err != nil {
		t.Fatal(err)
	}
}

// A publisher that answers with an error, or an index too large to be one,
// leaves the marketplace unread.
func TestMarketplaceEntriesReportsUnreadableIndexes(t *testing.T) {
	server := &marketIndexServer{status: http.StatusBadGateway}
	client, _ := marketClient(t, server)
	if _, err := client.Entries(context.Background()); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("failed index accepted: %v", err)
	}

	server = &marketIndexServer{index: strings.Repeat("x", 8<<20+1)}
	client, _ = marketClient(t, server)
	if _, err := client.Entries(context.Background()); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized index accepted: %v", err)
	}

	server = &marketIndexServer{index: `{}`, signature: strings.Repeat("x", 1025)}
	client, _ = marketClient(t, server)
	if _, err := client.Entries(context.Background()); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized signature accepted: %v", err)
	}

	if _, err := marketplace.New("http://127.0.0.1:1/").Entries(context.Background()); err == nil {
		t.Fatal("unreachable publisher accepted")
	}
}
