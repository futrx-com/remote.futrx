package transport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// readJSONBody decodes the request body into v, reading at most
// auth.MaxRequestBytes.
func readJSONBody(r *http.Request, v any) error {
	body := http.MaxBytesReader(nil, r.Body, auth.MaxRequestBytes)
	defer body.Close()
	if err := json.NewDecoder(body).Decode(v); err != nil {
		return fmt.Errorf("invalid json: %w", err)
	}
	return nil
}

// callerEmail returns the lower-cased email of the session the request
// carries, or "" when it carries none.
func callerEmail(r *http.Request, svc *service.Service) (string, error) {
	email, _, err := NewSessions(svc).Session(r)
	if err != nil {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(email)), nil
}
