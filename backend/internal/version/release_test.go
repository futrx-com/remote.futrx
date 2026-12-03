package version

import "testing"

func TestParseMigrationRelease(t *testing.T) {
	for _, tag := range []string{"dev", "qa-0.39.0-abcdef", "0.40", "1.2.", "1.2.+3"} {
		if _, ok := ParseRelease(tag); ok {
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
		a, okA := ParseRelease(tc.a)
		b, okB := ParseRelease(tc.b)
		if !okA || !okB || a.Compare(b) != tc.want {
			t.Errorf("compare %q to %q: %v %v %d", tc.a, tc.b, okA, okB, a.Compare(b))
		}
	}
}
