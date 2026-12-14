package shellquote

import (
	"os/exec"
	"testing"
)

// TestQuoteMatchesBash compares Quote with bash's own printf %q.
func TestQuoteMatchesBash(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	values := []string{
		"", "abc", "a b", "x~y", "~x", "a=~b", "a:~b", "#x", "x#", "a,b", "it's",
		"a$(b)", "a\nb", "\t", "é", "%^+@", "https://remote.example.com",
		"/opt/remote.futrx/data", "custom path '$(exit 99)", "a\x1bb", "a\x01b\\'",
		"semi;colon&amp|pipe", "{brace}[glob]*?", "`tick`\"dq\"", "back\\slash",
	}
	for _, value := range values {
		out, err := exec.Command(bash, "-c", `printf %q "$1"`, "quote", value).Output()
		if err != nil {
			t.Fatalf("bash printf %%q %q: %v", value, err)
		}
		if got := Quote(value); got != string(out) {
			t.Errorf("Quote(%q) = %s, bash = %s", value, got, out)
		}
	}
}
