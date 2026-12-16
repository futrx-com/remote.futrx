package tests

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// distributionFixture serves a signed catalog and archive through the same
// HTTPS client used by the server and the offline migration.
func distributionFixture(t *testing.T, archive []byte, commands []string, tc string) *marketplace.Client {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	key := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	hash := binaryDigest(archive)
	commandList, err := json.Marshal(commands)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, arch := range []string{"amd64", "arm64"} {
		rows = append(rows, fmt.Sprintf(`{"id":"uploaded-app","target":"linux/%s","file":"uploaded-app@1.0.0-linux-%s.zip","size":%d,"sha256":%q}`, arch, arch, len(archive), hash))
	}
	data := `{"format":"remote-binaries/v1","apps":[{"id":"uploaded-app","name":"Demo","description":"Example","version":"1.0.0","host":true,"commands":` + string(commandList) + `,"predecessors":["15","4"]}],"archives":[` + strings.Join(rows, ",") + `]}`
	switch tc {
	case "history":
		data = strings.Replace(data, `"15"`, `"1.0.0"`, 1)
	case "duplicate":
		data = strings.Replace(data, `"15"`, `"4"`, 1)
	case "schema":
		data = strings.Replace(data, "remote-binaries/v1", "remote-private-staging/v1", 1)
	case "filename":
		data = strings.Replace(data, "uploaded-app@1.0.0-linux-amd64.zip", "../invalid", 1)
	case "version":
		data = strings.Replace(data, "1.0.0", "../invalid", 1)
	case "target":
		data = strings.Replace(data, "linux/arm64", "linux/amd64", 1)
	}
	sig := ed25519.Sign(private, []byte(data))
	if tc == "tamper" {
		data += " "
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed/catalog.json":
			if tc == "redirect" {
				http.Redirect(w, r, "/other", http.StatusFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string][]byte{"payload": []byte(data), "signature": sig})
		case "/feed/" + hash + ".zip":
			if tc == "corrupt" {
				_, _ = w.Write(make([]byte, len(archive)))
				return
			}
			_, _ = w.Write(archive)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	pub := key
	if tc == "missing-key" {
		pub = nil
	}
	return marketplace.NewDistribution(server.URL+"/feed", pub, server.Client().Transport)
}

// TestDistribution verifies the HTTPS contract with temporary keys and a
// static test backend.
func TestDistribution(t *testing.T) {
	files := uploadedPackage()
	files["application.json"] = strings.Replace(uploadedManifest, `"id":`, `"backend":{"access":"admin"},"id":`, 1)
	files["bin/host"] = string(staticBackendFixture(t))
	archive, err := io.ReadAll(zipOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []string{"upgrade", "unknown", "tamper", "corrupt", "redirect", "history", "duplicate", "schema", "target", "filename", "version", "missing-key"} {
		t.Run(tc, func(t *testing.T) {
			client := distributionFixture(t, archive, []string{}, tc)
			ctx := t.Context()
			entries, err := client.Entries(ctx)
			if tc != "upgrade" && tc != "unknown" && tc != "corrupt" {
				if err == nil {
					t.Fatal("invalid feed accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			entry := entries["uploaded-app"]
			if entry.Name != "Demo" || !entry.Updates("4") || entry.Updates("3") || entry.Latest().Binary == nil {
				t.Fatal(entry)
			}
			catalog, store, _ := newTestRegistry(t)
			old := uploadedPackage()
			version := "4"
			if tc == "unknown" {
				version = "3"
			}
			old["application.json"] = strings.Replace(uploadedManifest, "1.0.0", version, 1)
			upload(t, catalog, old)
			svc := svcMarketplaceService(catalog, &svcFakeStore{}, nil, catalog, client)
			_, err = svcApply(t, svc, "uploaded-app", "1.0.0")
			if tc == "upgrade" {
				if err != nil {
					t.Fatal(err)
				}
				version = "1.0.0"
			} else if err == nil {
				t.Fatal("unexpected upgrade")
			}
			reloaded, err := service.NewCatalog(fixtureCatalog(), store)
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := reloaded.Get("uploaded-app"); !ok || got.Version != version {
				t.Fatal(got.Version)
			}
		})
	}
	for _, raw := range []string{"http://example.org", "https://user@example.org", "https://example.org?token=x"} {
		if _, err := marketplace.NewDistribution(raw, []byte("unused"), nil).Entries(t.Context()); err == nil {
			t.Fatal(raw)
		}
	}
}

// TestDistributionMigration uses an optional external fixture with a verified
// source catalog and a freshly exported binary feed. No packages are committed.
func TestDistributionMigration(t *testing.T) {
	dir := os.Getenv("REMOTE_TEST_DISTRIBUTION")
	if dir == "" {
		t.Skip("requires an offline release fixture")
	}
	key, err := os.ReadFile(filepath.Join(dir, "feed.pub"))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.FileServer(http.Dir(filepath.Join(dir, "feed"))))
	defer server.Close()
	client := marketplace.NewDistribution(server.URL, key, server.Client().Transport)
	entries, err := client.Entries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for id, entry := range entries {
		for _, prior := range append(entry.Predecessors(), "") {
			t.Run(id+"/"+prior, func(t *testing.T) {
				catalog, store, _ := newTestRegistry(t)
				if prior != "" {
					f, err := os.Open(filepath.Join(dir, "legacy", id+"@"+prior+".zip"))
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					if _, err = catalog.AddPackage(applications.PackageUpload{Filename: "legacy.zip", Archive: f, Actor: "admin@example.com"}); err != nil {
						t.Fatal(err)
					}
					if old, ok := catalog.Get(id); !ok || old.Version != prior {
						t.Fatal("incorrect legacy fixture")
					}
				}
				svc := svcMarketplaceService(catalog, &svcFakeStore{}, nil, catalog, client)
				version := entry.Latest().Version
				for range 2 {
					if _, err := svcApply(t, svc, id, version); err != nil {
						t.Fatal(err)
					}
				}
				reloaded, err := service.NewCatalog(fixtureCatalog(), store)
				if err != nil {
					t.Fatal(err)
				}
				if app, ok := reloaded.Get(id); !ok || app.Version != version {
					t.Fatal("upgrade lost after reload")
				}
				if _, ok := reloaded.BackendSource(id); ok {
					t.Fatal("source backend still present")
				}
				if err = reloaded.RemovePackage(id); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// redirectTransport simulates the Pages and GitHub responses without network access.
type redirectTransport func(*http.Request) (*http.Response, error)

func (f redirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestMarketplaceRedirects(t *testing.T) {
	const base = "https://remote.futrx.com/api/marketplace/v1/"
	const github = "https://github.com/futrx-com/remote-applications/releases/download/marketplace-v1/"
	const asset = "https://release-assets.githubusercontent.com/github-production-release-asset/123?sig=temporary"
	hash := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name    string
		hops    []string
		allowed bool
	}{
		{"release", []string{github + hash + ".zip", asset}, true},
		{"other-host", []string{"https://example.org/" + hash + ".zip"}, false},
		{"downgrade", []string{strings.Replace(github, "https:", "http:", 1) + hash + ".zip"}, false},
		{"credentials", []string{strings.Replace(github, "://", "://user@", 1) + hash + ".zip"}, false},
		{"wrong-file", []string{github + "other.zip"}, false},
		{"other-repo", []string{strings.Replace(github, "remote-applications", "other", 1) + hash + ".zip"}, false},
		{"unexpected-cdn", []string{github + hash + ".zip", "https://example.org/file"}, false},
		{"extra-hop", []string{github + hash + ".zip", asset, asset}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			transport := redirectTransport(func(req *http.Request) (*http.Response, error) {
				resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: http.NoBody}
				if calls < len(tc.hops) {
					resp.StatusCode = 302
					resp.Header.Set("Location", tc.hops[calls])
				}
				calls++
				return resp, nil
			})
			client := marketplace.NewDistribution(base, []byte("unused"), transport)
			archive, err := client.OpenArchive(t.Context(), service.MarketplaceRelease{URL: base + hash + ".zip", SHA256: hash, Binary: &applications.BinaryRelease{}})
			if err == nil {
				archive.Body.Close()
			}
			want := len(tc.hops)
			if tc.allowed {
				want++
			}
			if (err == nil) != tc.allowed || calls != want {
				t.Fatalf("requests = %d, err = %v", calls, err)
			}
		})
	}
}
