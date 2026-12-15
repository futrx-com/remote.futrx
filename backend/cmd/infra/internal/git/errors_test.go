package git

import "testing"

func TestRedact(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"user and token", "https://x-access-token:abc@github.com/a.git", "https://***@github.com/a.git"},
		{"bare token user", "fatal: https://abc@github.com/a.git", "fatal: https://***@github.com/a.git"},
		{"public URL", "https://github.com/a.git", "https://github.com/a.git"},
		{"file URL", "file:///tmp/origin", "file:///tmp/origin"},
		{"at sign in path", "https://github.com/a@b.git", "https://github.com/a@b.git"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := redact(c.text); got != c.want {
				t.Fatalf("redact(%q) = %q, want %q", c.text, got, c.want)
			}
		})
	}
}
