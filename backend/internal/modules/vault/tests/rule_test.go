package tests

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

func TestRulesAllowOnlyWhatTheyName(t *testing.T) {
	for _, tc := range []struct {
		rule, method, path, query string
		want                      bool
	}{
		{"GET /**", "GET", "/servers/1", "", true},
		{"GET /**", "GET", "", "", true},
		{"GET /**", "HEAD", "/servers", "", true},
		{"GET /**", "POST", "/servers", "", false},
		{"* /servers/*", "DELETE", "/servers/1", "", true},
		{"* /servers/*", "DELETE", "/servers/1/actions", "", false},
		{"GET /servers", "GET", "/servers/", "", false},
		{"GET /servers", "GET", "/Servers", "", false},
		{"GET /servers/**", "GET", "/servers", "", true},
		{"GET /servers/**", "GET", "/serversx", "", false},
		{"get /a*z/b", "GET", "/abcz/b", "", true},
		{"get /a*z/b", "GET", "/abc/b", "", false},
		{"GET /a*b*c", "GET", "/abc", "", true},
		{"GET /a*b*c", "GET", "/acb", "", false},
		{"GET /ab*ba", "GET", "/aba", "", false},
		// An escaped slash may be read as a separator by the site.
		{"GET /projects/*", "GET", "/projects/group%2Fname", "", false},
		{"GET /projects/**", "GET", "/projects/group%2Fname", "", true},
		{"GET /projects/*", "GET", "/projects/a%5Cb", "", false},

		// Some frameworks take the method or path from the query.
		{"GET /posts/**", "GET", "/posts/1", "_method=DELETE&force=true", false},
		{"GET /posts/**", "GET", "/posts/1", "a=1;.METHOD=DELETE", false},
		{"GET /posts/**", "GET", "/posts/1", "%5Fmethod[]=DELETE", false},
		{"GET /posts/**", "GET", "/posts/1", "rest_route=/users", false},
		{"GET /posts/**", "GET", "/posts/1", "rest[route=/users", false},
		{"GET /posts/**", "GET", "/posts/1", "rest%5Broute=/users", false},
		{"GET /posts/**", "GET", "/posts/1", "_method%00x=DELETE", false},
		{"GET /posts/**", "GET", "/posts/1", "filter[method]=x&rest=1", true},
		{"GET /**", "GET", "/posts/1", "X-HTTP-Method-Override=PUT", false},
		{"GET /**", "GET", "/posts/1", "%zz=1", false},
		{"GET /**", "GET", "/posts/1", "method=x&page=2&sort_method=y", true},
		{"* /**", "GET", "/posts/1", "_method=DELETE", true},
		{"* /posts/**", "GET", "/posts/1", "rest_route=/users", false},

		{"FETCH /o/r", "GET", "/o/r.git/info/refs", "service=git-upload-pack", true},
		{"FETCH /o/r.git", "GET", "/o/r/info/refs", "service=git-upload-pack", true},
		{"FETCH /o/r", "POST", "/o/r.git/git-upload-pack", "", true},
		{"FETCH /o/r", "GET", "/o/r.git/info/refs", "service=git-receive-pack", false},
		{"FETCH /o/r", "POST", "/o/r.git/git-receive-pack", "", false},
		{"FETCH /o/r", "GET", "/o/r.git/info/refs", "", false},
		{"FETCH /o/r", "GET", "/o/r.git/info/refs", "service=git-upload-pack&service=git-receive-pack", false},
		{"FETCH /o/r", "GET", "/o/other.git/info/refs", "service=git-upload-pack", false},
		{"FETCH /o/r", "GET", "/o/r", "", false},
		{"PUSH /o/r", "POST", "/o/r.git/git-receive-pack", "", true},
		{"PUSH /o/r", "POST", "/o/r.git/git-upload-pack", "", true},
		{"PUSH /o/r", "DELETE", "/o/r.git/git-receive-pack", "", false},
		{"PUSH /o/app-*", "POST", "/o/app-x.git/git-receive-pack", "", true},
		{"PUSH /o/app-*", "POST", "/o/core.git/git-receive-pack", "", false},
	} {
		rule, err := vault.ParseRule(tc.rule)
		if err != nil {
			t.Fatalf("ParseRule(%q): %v", tc.rule, err)
		}
		path, err := vault.ParseRequestPath(tc.path)
		if err != nil {
			t.Fatalf("ParseRequestPath(%q): %v", tc.path, err)
		}
		if got := rule.Allows(tc.method, path, tc.query); got != tc.want {
			t.Errorf("%q allows %s %s?%s = %v, want %v", tc.rule, tc.method, tc.path, tc.query, got, tc.want)
		}
	}
}

func TestPathsThatCouldLeaveTheirFolderAreRefused(t *testing.T) {
	for _, path := range []string{
		"/public/../admin", "/public/%2e%2e/admin", "/public/.%2E/admin", "/public/%252e%252e/admin",
		"/public/..;/admin", "/public/..;x=1/admin", "/public/x%2F..%2Fadmin", "/public/x%5c..%5cadmin",
		"/public/./x", "/public/%2e%2e%2fadmin", "/public/a%00b", "/public/a%0d%0ab", "/public/%zz", "/public/%20..",
	} {
		if _, err := vault.ParseRequestPath(path); !errors.Is(err, vault.ErrInvalidRequest) {
			t.Errorf("ParseRequestPath(%q) = %v, want ErrInvalidRequest", path, err)
		}
	}
	for _, path := range []string{"", "/", "/a..b/...", "/v1.2/x%20y", "/100%25", "/a//b"} {
		if _, err := vault.ParseRequestPath(path); err != nil {
			t.Errorf("ParseRequestPath(%q) = %v", path, err)
		}
	}
}

func TestInvalidRulesAreRefused(t *testing.T) {
	for _, text := range []string{
		"", "GET", "GET v1", "GET /a b", "LOOK /a", "TRACE /**", "GET /a/**/b", "GET /a**", "GET /a?x=1", "GET /%2e", "GET /a/../b", "PUSH /", "PUSH /o/.git",
	} {
		if _, err := vault.ParseRule(text); !errors.Is(err, vault.ErrInvalidRule) {
			t.Errorf("ParseRule(%q) = %v, want ErrInvalidRule", text, err)
		}
	}
	rule, err := vault.ParseRule("  push   /o/r.git ")
	if err != nil || rule.String() != "PUSH /o/r" {
		t.Fatalf("normalized rule = %q, %v", rule, err)
	}
}
