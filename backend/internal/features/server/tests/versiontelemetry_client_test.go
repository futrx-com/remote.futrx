package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/integration/versiontelemetry"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

func TestReportVersionPostsMinimalPayload(t *testing.T) {
	type requestRecord struct {
		method      string
		path        string
		contentType string
		userAgent   bool
		body        string
	}
	records := make(chan requestRecord, 1)
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasUserAgent := r.Header["User-Agent"]
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
		}
		records <- requestRecord{
			method:      r.Method,
			path:        r.URL.Path,
			contentType: r.Header.Get("Content-Type"),
			userAgent:   hasUserAgent,
			body:        string(body),
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer collector.Close()

	client := versiontelemetry.New(collector.URL+"/api/telemetry/version", server.TelemetryTimeout)
	report := service.VersionReport{
		InstallationID: "abababababababababababababababab",
		Version:        "0.21.0",
	}
	if err := client.ReportVersion(context.Background(), report); err != nil {
		t.Fatal(err)
	}

	record := <-records
	if record.method != http.MethodPost || record.path != "/api/telemetry/version" {
		t.Fatalf("request = %s %s", record.method, record.path)
	}
	if record.contentType != "application/json" {
		t.Fatalf("content type = %q", record.contentType)
	}
	if record.userAgent {
		t.Fatal("request unexpectedly included User-Agent")
	}
	wantBody := `{"installationId":"abababababababababababababababab","version":"0.21.0"}`
	if record.body != wantBody {
		t.Fatalf("body = %q, want %q", record.body, wantBody)
	}
}

func TestReportVersionRejectsNonSuccessStatus(t *testing.T) {
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer collector.Close()

	client := versiontelemetry.New(collector.URL, time.Second)
	err := client.ReportVersion(context.Background(), service.VersionReport{})
	if err == nil || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatalf("error = %v, want HTTP 503", err)
	}
}

func TestReportVersionRejectsRedirects(t *testing.T) {
	var redirected atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Add(1)
	}))
	defer target.Close()
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer collector.Close()

	client := versiontelemetry.New(collector.URL, time.Second)
	err := client.ReportVersion(context.Background(), service.VersionReport{})
	if err == nil || !errors.Is(err, server.ErrTelemetryRedirect) {
		t.Fatalf("error = %v, want redirect rejection", err)
	}
	if redirected.Load() != 0 {
		t.Fatal("telemetry client followed redirect")
	}
}

func TestReportVersionHonorsShortHTTPTimeout(t *testing.T) {
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer collector.Close()

	client := versiontelemetry.New(collector.URL, 20*time.Millisecond)
	started := time.Now()
	err := client.ReportVersion(context.Background(), service.VersionReport{})
	if err == nil || !strings.Contains(err.Error(), "send version telemetry") {
		t.Fatalf("error = %v, want a send timeout", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("timeout took %s, want under 1s", elapsed)
	}
}

func TestReportVersionRejectsAnInvalidEndpoint(t *testing.T) {
	client := versiontelemetry.New("://collector", time.Second)
	err := client.ReportVersion(context.Background(), service.VersionReport{})
	if err == nil || !strings.Contains(err.Error(), "create version telemetry request") {
		t.Fatalf("error = %v, want the request to be refused", err)
	}
}
