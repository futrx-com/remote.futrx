package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
)

func TestProjectReservedSeparatorReturnsBadRequest(t *testing.T) {
	response := httptest.NewRecorder()
	transport.SendError(response, project.ErrReservedNameSeparator)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "consecutive hyphens") {
		t.Fatal(response.Code, response.Body.String())
	}
}
