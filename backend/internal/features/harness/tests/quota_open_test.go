package tests

import (
	"context"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
)

// TestQuotaOpenKeepsReadingsAcrossRestarts checks that a reading recorded by
// a service opened over a folder is there when the folder is opened again.
func TestQuotaOpenKeepsReadingsAcrossRestarts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first, err := quota.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	first.Record(ctx, service.ProviderCodex, "work", service.Quota{Window: service.QuotaWindowWeekly, Status: "allowed", MeasuredAt: 456})

	second, err := quota.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	views := second.View()
	if len(views) != 1 || views[0].Provider != "codex" || views[0].AccountID != "work" ||
		views[0].Weekly == nil || views[0].Weekly.Status != "allowed" {
		t.Fatalf("readings after reopening = %#v", views)
	}
}
