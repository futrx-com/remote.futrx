package withclaude

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// checkKeyFormat rejects a key that cannot be one, without asking the
// vendor: an empty one, or one with spaces or control characters.
func checkKeyFormat(key string) error {
	if key == "" || strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return ErrMalformedKey
	}
	return nil
}

// BearerCheck returns the check of a vendor that answers a GET of url,
// such as its model list, with the key as a bearer token: 401 or 403 for a
// key it rejects.
func BearerCheck(url string) KeyCheck {
	return func(ctx context.Context, client *http.Client, key string) error {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrKeyCheckUnavailable, err)
		}
		return keyVerdict(client, request, key, http.StatusOK)
	}
}

// MessagesCheck returns the check of a vendor that has no endpoint to read
// with a key: it sends the Anthropic-compatible endpoint at baseURL a
// message request for model with no messages, which the vendor refuses
// with a 400 when it takes the key, and a 401 or 403 when it does not.
// Nothing is generated, so nothing is spent.
func MessagesCheck(baseURL, model string) KeyCheck {
	return func(ctx context.Context, client *http.Client, key string) error {
		body := `{"model":` + strconv.Quote(model) + `,"max_tokens":1,"messages":[]}`
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(baseURL, "/")+messagesPath, strings.NewReader(body))
		if err != nil {
			return fmt.Errorf("%w: %v", ErrKeyCheckUnavailable, err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(anthropicVersionHeader, anthropicVersion)
		return keyVerdict(client, request, key, http.StatusBadRequest)
	}
}

// keyVerdict sends request with key as a bearer token through client and
// reads the vendor's verdict from the status: 401 or 403 is
// auth.ErrAPIKeyRejected; a 2xx or accepted means it took the key; any
// other answer or failure is ErrKeyCheckUnavailable.
func keyVerdict(client *http.Client, request *http.Request, key string, accepted int) error {
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Accept", "application/json")
	response, err := httpClient(client).Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrKeyCheckUnavailable, err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxKeyCheckBytes))
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return auth.ErrAPIKeyRejected
	case response.StatusCode == accepted || response.StatusCode >= 200 && response.StatusCode <= 299:
		return nil
	}
	return fmt.Errorf("%w: the vendor answered %s", ErrKeyCheckUnavailable, response.Status)
}

// httpClient returns client, or, when it is nil, a client that gives up
// after keyCheckTimeout and does not follow redirects, which could carry
// the key to another host.
func httpClient(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return &http.Client{
		Timeout:       keyCheckTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
