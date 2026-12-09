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

func TestModifiedArchiveRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("changed")) }))
	defer server.Close()
	if _, err := (Version{URL: server.URL, SHA256: "invalid"}).Archive(context.Background()); err == nil {
		t.Fatal("bad digest accepted")
	}
}
