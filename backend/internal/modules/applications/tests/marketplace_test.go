package tests

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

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

func TestDistributionTransport(t *testing.T) {
	hash := strings.Repeat("a", 64)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog.json":
			w.WriteHeader(http.StatusBadGateway)
		case "/" + hash + ".zip":
			io.WriteString(w, "zip bytes")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := marketplace.NewDistribution(server.URL, []byte("test"), server.Client().Transport)
	ctx := context.Background()
	if _, err := client.Entries(ctx); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("unavailable index: %v", err)
	}
	release := service.MarketplaceRelease{URL: server.URL + "/" + hash + ".zip", SHA256: hash}
	if _, err := client.OpenArchive(ctx, release); err == nil {
		t.Fatal("source download accepted")
	}
	release.Binary = &applications.BinaryRelease{}
	archive, err := client.OpenArchive(ctx, release)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Body.Close()
	data, err := io.ReadAll(archive.Body)
	if err != nil || string(data) != "zip bytes" || archive.ContentLength != int64(len(data)) {
		t.Fatalf("archive = %q (%d), %v", data, archive.ContentLength, err)
	}
	release.URL = server.URL + "/other"
	if _, err := client.OpenArchive(ctx, release); err == nil {
		t.Fatal("non-catalog URL accepted")
	}
}
