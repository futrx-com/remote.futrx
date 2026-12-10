package marketplace

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUnsignedIndexRefused(t *testing.T) {
	if _, err := decodeIndex([]byte(`{"schema":1,"applications":{}}`), []byte(base64.StdEncoding.EncodeToString(make([]byte, 64)))); err == nil {
		t.Fatal("unsigned index accepted")
	}
}

func TestReleaseOrderUsesPublishedHistory(t *testing.T) {
	entry := Entry{Versions: []Version{{Version: "9"}, {Version: "10"}, {Version: "stable"}}}
	if !entry.Updates("9") || !entry.Updates("10") || entry.Updates("stable") || entry.Updates("custom") {
		t.Fatal("unexpected release ordering")
	}
}

func TestOpenArchiveRefusesFailedRequest(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	if _, err := (Version{URL: server.URL}).OpenArchive(context.Background()); err == nil {
		t.Fatal("failed download accepted")
	}
}
