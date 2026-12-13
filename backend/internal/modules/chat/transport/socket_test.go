package transport

import "testing"

func TestNormalizeTimeZoneKeepsAnIANAZone(t *testing.T) {
	for _, zone := range []string{"Africa/Cairo", "America/Los_Angeles", "UTC"} {
		if got := normalizeTimeZone(zone); got != zone {
			t.Fatalf("normalizeTimeZone(%q) = %q", zone, got)
		}
	}
}

func TestNormalizeTimeZoneDropsWhatTheHostCannotResolve(t *testing.T) {
	for _, zone := range []string{"", "  ", "Mars/Olympus", "../etc/passwd", "Europe/Berlin "} {
		got := normalizeTimeZone(zone)
		if zone == "Europe/Berlin " && got != "Europe/Berlin" {
			t.Fatalf("normalizeTimeZone(%q) = %q, want the trimmed zone", zone, got)
		}
		if zone != "Europe/Berlin " && got != "" {
			t.Fatalf("normalizeTimeZone(%q) = %q, want empty", zone, got)
		}
	}
}
