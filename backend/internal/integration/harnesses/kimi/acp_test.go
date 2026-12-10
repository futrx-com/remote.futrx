package kimi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestACPForkDistinguishesMissingGiverFromOtherErrors(t *testing.T) {
	input, err := os.Create(filepath.Join(t.TempDir(), "request"))
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	client := &acpClient{input: input, replies: make(chan acpFrame, 1)}
	for _, tc := range []struct {
		response string
		missing  bool
	}{
		{`{"code":-32602,"data":{"session_id":"Session not found"}}`, true},
		{`{"code":-32602,"data":{"model":"Model not found"}}`, false},
		{`{"code":-32000,"message":"authentication required"}`, false},
	} {
		client.replies <- acpFrame{ID: 2, Error: json.RawMessage(tc.response)}
		_, err := client.request(context.Background(), 2, "session/fork", nil, nil)
		if err == nil || errors.Is(err, harness.ErrCompactionUnavailable) != tc.missing {
			t.Fatalf("fork response %s: %v", tc.response, err)
		}
	}
}
