package minimax

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// apiKeyValidationClient sends HTTP requests to MiniMax. *http.Client
// satisfies it, and tests substitute a test server's client.
type apiKeyValidationClient interface {
	Do(*http.Request) (*http.Response, error)
}

// apiKeyValidator checks MiniMax Token Plan keys against the Token Plan
// remains endpoint, and reads the plan's quota rows for plan usage.
type apiKeyValidator struct {
	client   apiKeyValidationClient
	endpoint string
}

// newAPIKeyValidator returns a validator for endpoints' Token Plan endpoint
// that sends its requests with endpoints' client, or with apiClient's default.
func newAPIKeyValidator(endpoints APIEndpoints) *apiKeyValidator {
	return &apiKeyValidator{
		client:   apiClient(endpoints.Client),
		endpoint: endpoints.TokenPlanURL,
	}
}

// apiClient returns client, or, when it is nil, a new client that times out
// after MiniMaxAPIValidationTimeout and does not follow redirects.
func apiClient(client *http.Client) apiKeyValidationClient {
	if client != nil {
		return client
	}
	return &http.Client{
		Timeout: MiniMaxAPIValidationTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ValidateAPIKeyFormat returns ErrTokenPlanKeyRequired unless key has the
// Token Plan key prefix. It makes no network request.
func (*apiKeyValidator) ValidateAPIKeyFormat(key string) error {
	if !strings.HasPrefix(key, MiniMaxTokenPlanKeyPrefix) {
		return ErrTokenPlanKeyRequired
	}
	return nil
}

// ValidateAPIKey checks key's format and that MiniMax's Token Plan endpoint
// accepts it. It returns auth.ErrAPIKeyRejected for a rejected key and
// ErrAPIKeyValidationUnavailable when MiniMax gives no usable answer.
func (v *apiKeyValidator) ValidateAPIKey(ctx context.Context, key string) error {
	_, err := v.tokenPlan(ctx, key)
	return err
}

// tokenPlan returns the same authenticated response used to validate a key.
// The usage reader can inspect its quota rows without a second API request.
func (v *apiKeyValidator) tokenPlan(ctx context.Context, key string) ([]json.RawMessage, error) {
	if err := v.ValidateAPIKeyFormat(key); err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.endpoint, nil)
	if err != nil {
		return nil, ErrAPIKeyValidationUnavailable
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+key)

	response, err := v.client.Do(request)
	if err != nil {
		return nil, ErrAPIKeyValidationUnavailable
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, auth.ErrAPIKeyRejected
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w (HTTP %d)", ErrAPIKeyValidationUnavailable, response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxAPIKeyValidationResponseBytes+1))
	if err != nil || len(body) > maxAPIKeyValidationResponseBytes {
		return nil, ErrAPIKeyValidationUnavailable
	}
	var tokenPlan struct {
		BaseResponse *struct {
			StatusCode int `json:"status_code"`
		} `json:"base_resp"`
		ModelRemains *[]json.RawMessage `json:"model_remains"`
	}
	if err := json.Unmarshal(body, &tokenPlan); err != nil || tokenPlan.BaseResponse == nil {
		return nil, ErrAPIKeyValidationUnavailable
	}
	switch tokenPlan.BaseResponse.StatusCode {
	case 0:
		if tokenPlan.ModelRemains == nil {
			return nil, ErrAPIKeyValidationUnavailable
		}
		return *tokenPlan.ModelRemains, nil
	case 1004, 1008, 2049:
		return nil, auth.ErrAPIKeyRejected
	default:
		return nil, ErrAPIKeyValidationUnavailable
	}
}

var _ auth.APIKeyValidator = (*apiKeyValidator)(nil)
var _ auth.APIKeyFormatValidator = (*apiKeyValidator)(nil)
