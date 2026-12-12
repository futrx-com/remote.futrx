package tests

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"os"
	"path/filepath"
	"testing"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestRuntimeVerifyAccountSessionUsesOnlySelectedHome(t *testing.T) {
	for _, tc := range []struct {
		provider service.ProviderID
		path     string
	}{
		{service.ProviderCodex, "sessions/2026/12/02/rollout-date-thread.jsonl"},
		{service.ProviderClaude, "projects/project/thread.jsonl"},
	} {
		t.Run(string(tc.provider), func(t *testing.T) {
			owner, other := t.TempDir(), t.TempDir()
			path := filepath.Join(owner, tc.path)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
			for _, test := range []struct {
				home, id string
				want     error
			}{{owner, "thread", nil}, {other, "thread", harness.ErrUnverifiedSession}, {owner, "*", harness.ErrUnverifiedSession}} {
				err := harnessruntime.VerifyAccountSession(context.Background(), tc.provider, test.id, "", test.home, "")
				if !errors.Is(err, test.want) {
					t.Fatalf("session %q: %v", test.id, err)
				}
			}
		})
	}
}
