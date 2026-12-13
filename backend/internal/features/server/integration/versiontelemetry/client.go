// Package versiontelemetry sends the application's minimal version report to
// remote.futrx.com.
package versiontelemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

var _ service.TelemetryReporter = (*Client)(nil)

// Client posts version reports to the collector. It never follows a
// redirect and never sends a User-Agent.
type Client struct {
	httpClient *http.Client
	endpoint   string
}

// New returns a Client that posts to endpoint, giving each post at most
// timeout. The wiring passes server.TelemetryEndpoint and
// server.TelemetryTimeout.
func New(endpoint string, timeout time.Duration) *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return server.ErrTelemetryRedirect
			},
		},
		endpoint: endpoint,
	}
}

// ReportVersion posts {"installationId":...,"version":...} and returns an
// error unless the collector answers with a 2xx status.
func (c *Client) ReportVersion(
	ctx context.Context,
	report service.VersionReport,
) error {
	payload, err := json.Marshal(struct {
		InstallationID string `json:"installationId"`
		Version        string `json:"version"`
	}{InstallationID: report.InstallationID, Version: report.Version})
	if err != nil {
		return fmt.Errorf("encode version telemetry: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create version telemetry request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header["User-Agent"] = nil

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send version telemetry: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("send version telemetry: HTTP %d", response.StatusCode)
	}
	return nil
}
