package tests

import (
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestServiceRuntimeEnvironmentIsSortedAndRejectsInvalidNames(t *testing.T) {
	got := service.RuntimeEnvironment(map[string]string{
		"Z_TOKEN": "z",
		"A_URL":   "a",
		"bad-key": "ignored",
		"9BAD":    "ignored",
	})
	want := []string{"A_URL=a", "Z_TOKEN=z"}
	if !slices.Equal(got, want) {
		t.Fatalf("RuntimeEnvironment() = %#v, want %#v", got, want)
	}
}

func TestServiceWithRuntimeEnvironmentReplacesExistingValues(t *testing.T) {
	got := service.WithRuntimeEnvironment(
		[]string{"PATH=/bin", "REMOTE_APPLICATION_GRANT=stale", "KEEP=yes"},
		map[string]string{"REMOTE_APPLICATION_GRANT": "fresh"},
	)
	want := []string{"PATH=/bin", "KEEP=yes", "REMOTE_APPLICATION_GRANT=fresh"}
	if !slices.Equal(got, want) {
		t.Fatalf("WithRuntimeEnvironment() = %#v, want %#v", got, want)
	}
}
