package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrationScreen(t *testing.T) {
	dir := t.TempDir()
	handler := migrationHandler(dir)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/chats/abcdef"}, {"POST", "/api/chats"}, {"GET", "/auth/verify"},
		{"GET", "/internal/tls-ask"}, {"GET", "/ws"}, {"POST", "/build.json"},
	} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: %v", tc.method, tc.path, w.Result())
		}
		if tc.path == "/chats/abcdef" && !strings.Contains(w.Body.String(), "<progress") {
			t.Fatal("chat navigation did not receive a progress bar")
		}
	}
	for _, progress := range []string{"50", "failed"} {
		if err := os.WriteFile(filepath.Join(dir, "progress"), []byte(progress), 0600); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/build.json", nil))
		var state struct {
			Build   string
			Percent int
			Failed  bool
		}
		if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(state.Build, migrationBuild+"-") || state.Failed != (progress == "failed") || (progress == "50" && state.Percent != 50) {
			t.Fatalf("unexpected progress: %+v", state)
		}
	}
}
