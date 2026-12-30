package tests

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

func TestPathsThatCouldLeaveTheirFolderAreRefused(t *testing.T) {
	for _, path := range []string{
		"/public/../admin", "/public/%2e%2e/admin", "/public/.%2E/admin", "/public/%252e%252e/admin",
		"/public/..;/admin", "/public/..;x=1/admin", "/public/x%2F..%2Fadmin", "/public/x%5c..%5cadmin",
		"/public/./x", "/public/%2e%2e%2fadmin", "/public/a%00b", "/public/a%0d%0ab", "/public/%zz", "/public/%20..",
	} {
		if err := vault.CheckPath(path); !errors.Is(err, vault.ErrInvalidRequest) {
			t.Errorf("CheckPath(%q) = %v, want ErrInvalidRequest", path, err)
		}
	}
	for _, path := range []string{"", "/", "/a..b/...", "/v1.2/x%20y", "/100%25", "/a//b", "/projects/group%2Fname"} {
		if err := vault.CheckPath(path); err != nil {
			t.Errorf("CheckPath(%q) = %v", path, err)
		}
	}
}

func TestQueriesThatMayChangeTheMethodOrPath(t *testing.T) {
	for query, want := range map[string]bool{
		"_method=DELETE&force=true": true, "a=1;.METHOD=DELETE": true, "%5Fmethod[]=DELETE": true, "_method%00x=DELETE": true,
		"rest_route=/users": true, "rest[route=/users": true, "rest%5Broute=/users": true, "X-HTTP-Method-Override=PUT": true, "%zz=1": true,
		"": false, "filter[method]=x&rest=1": false, "method=x&page=2&sort_method=y": false,
	} {
		if got := vault.OverridesRequest(query); got != want {
			t.Errorf("OverridesRequest(%q) = %v, want %v", query, got, want)
		}
	}
}

func TestGitRequestsAreRecognized(t *testing.T) {
	for _, tc := range []struct {
		method, path, query string
		want                bool
	}{
		{"GET", "/o/r.git/info/refs", "service=git-upload-pack", true},
		{"GET", "/o/r/info/refs", "service=git-receive-pack", true},
		{"POST", "/o/r.git/git-upload-pack", "", true},
		{"POST", "/o/r.git/git-receive-pack", "", true},
		{"GET", "/o/r.git/info/refs", "", false},
		{"GET", "/o/r", "service=git-upload-pack", false},
		{"DELETE", "/o/r.git/git-receive-pack", "", false},
		{"POST", "/api/v4/projects", "", false},
		{"POST", "", "", false},
	} {
		if got := vault.IsGitRequest(tc.method, tc.path, tc.query); got != tc.want {
			t.Errorf("IsGitRequest(%s %s?%s) = %v, want %v", tc.method, tc.path, tc.query, got, tc.want)
		}
	}
}

func TestOnlySitesThatMayHostGitHaveRemotes(t *testing.T) {
	for site, want := range map[string]bool{
		"https://github.com": true, "https://gitlab.com/group": true, "https://git.example.com:8443": true,
		"http://git.example.com": true,
		"https://api.github.com": false, "https://api.hetzner.cloud/v1": false,
	} {
		if got := len(vault.Secret{BaseURL: site}.GitRemotes()) > 0; got != want {
			t.Errorf("%s has Git remotes = %v, want %v", site, got, want)
		}
	}
}
