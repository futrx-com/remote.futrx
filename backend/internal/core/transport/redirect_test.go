package transport

import (
	"strings"
	"testing"
)

func TestIsSafeReturnTo(t *testing.T) {
	const base = "https://remote.test"
	for raw, want := range map[string]bool{
		"https://remote.test/chats/1":      true,
		"https://dev.remote.test/":         true,
		"https://p--app.remote.test/x?y=1": true,
		"":                                 false,
		"http://remote.test/":              false,
		"https://evil.test/":               false,
		"https://remote.test.evil.test/":   false,
		"//remote.test/":                   false,
		"https://" + strings.Repeat("a", 2048) + ".remote.test/": false,
	} {
		if got := IsSafeReturnTo(raw, base); got != want {
			t.Errorf("IsSafeReturnTo(%q) = %v, want %v", raw, got, want)
		}
	}
	if IsSafeReturnTo("https://remote.test/", "::not a url") {
		t.Error("accepted a return address with an invalid base")
	}
}
