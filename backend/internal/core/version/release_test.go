package version_test

import (
	"testing"

	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
)

func TestParseMigrationRelease(t *testing.T) {
	for _, tag := range []string{"dev", "qa-0.39.0-abcdef", "0.40", "1.2.", "1.2.+3"} {
		if _, ok := coreversion.ParseRelease(tag); ok {
			t.Errorf("accepted %q", tag)
		}
	}
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"v0.9.9", "0.10.0", -1},
		{"0.40.0.1", "0.40.0", 1},
		{"0.40.0", "0.40.0.0", 0},
	} {
		a, okA := coreversion.ParseRelease(tc.a)
		b, okB := coreversion.ParseRelease(tc.b)
		if !okA || !okB || a.Compare(b) != tc.want {
			t.Errorf("compare %q to %q: %v %v %d", tc.a, tc.b, okA, okB, a.Compare(b))
		}
	}
}

func TestReleaseString(t *testing.T) {
	for tag, want := range map[string]string{"v0.42.4": "0.42.4", "0.40.0.1": "0.40.0.1", "007.1.02": "7.1.2"} {
		release, ok := coreversion.ParseRelease(tag)
		if !ok || release.String() != want {
			t.Errorf("ParseRelease(%q).String() = %q, %v; want %q", tag, release.String(), ok, want)
		}
	}
	if got := (coreversion.Release{}).String(); got != "" {
		t.Errorf("empty release = %q", got)
	}
	if got := (coreversion.Release{1, 2}).Compare(coreversion.Release{1, 2, 1}); got != -1 {
		t.Errorf("shorter release compared %d, want -1", got)
	}
}
