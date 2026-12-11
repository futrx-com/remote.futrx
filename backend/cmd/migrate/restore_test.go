package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	containerapps "github.com/futrx-com/remote.futrx.com/internal/integration/containers/applications"
)

// marketplace is a signed release index served from disk, in the layout of
// futrx-com/remote-applications' GitHub releases.
type marketplace struct {
	dir, key string
	private  ed25519.PrivateKey
	index    map[string]any
}

func newMarketplace(t *testing.T) *marketplace {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	m := &marketplace{dir: t.TempDir(), private: private, index: map[string]any{}}
	m.key = filepath.Join(m.dir, "index-signing.pub")
	writeFile(t, m.key, string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
	return m
}

// publish adds a release of a small UI application to the index.
func (m *marketplace) publish(t *testing.T, id, version string) string {
	t.Helper()
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	for name, body := range map[string]string{
		"application.json":   `{"id":"` + id + `","name":"App ` + id + `","version":"` + version + `","scopes":["project","global"]}`,
		"ui/scripts/main.js": "export default () => {}\n",
		"README.md":          "# " + id + "\n",
	} {
		f, err := w.Create(id + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(m.dir, id+"@"+version, id+"-"+version+".zip")
	writeFile(t, file, archive.String())
	sum := sha256.Sum256(archive.Bytes())
	entry, _ := m.index[id].(map[string]any)
	if entry == nil {
		entry = map[string]any{"name": "App " + id, "description": "fixture", "versions": []any{}}
		m.index[id] = entry
	}
	entry["versions"] = append(entry["versions"].([]any), map[string]any{
		"version": version, "sha256": hex.EncodeToString(sum[:]), "url": "file://" + file,
	})
	return hex.EncodeToString(sum[:])
}

// sign writes index.json and a signature over signed, which is the index
// itself unless a test substitutes other bytes.
func (m *marketplace) sign(t *testing.T, tamper func([]byte) []byte) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"schema": 1, "applications": m.index})
	if err != nil {
		t.Fatal(err)
	}
	signed := data
	if tamper != nil {
		signed = tamper(data)
	}
	writeFile(t, filepath.Join(m.dir, "index", "index.json"), string(data))
	writeFile(t, filepath.Join(m.dir, "index", "index.json.sig"),
		base64.StdEncoding.EncodeToString(ed25519.Sign(m.private, signed)))
}

func writeFile(t *testing.T, name, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// installed writes instance records in the shape fileapplications stores.
func installed(t *testing.T, dataDir, file string, applicationIDs ...string) {
	t.Helper()
	records := map[string]map[string]string{}
	for i, id := range applicationIDs {
		records["instance-"+string(rune('a'+i))] = map[string]string{"id": "x", "applicationId": id, "status": "running"}
	}
	data, _ := json.Marshal(records)
	writeFile(t, filepath.Join(dataDir, "applications", file), string(data))
}

func restore(t *testing.T, m *marketplace, dataDir string) (string, error) {
	t.Helper()
	for _, tool := range []string{"sh", "jq", "curl", "unzip", "openssl", "sha256sum", "base64"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	script, err := fs.ReadFile(releases, "releases/0.42.0/host.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-eu", "-s")
	cmd.Stdin = bytes.NewReader(script)
	cmd.Env = append(os.Environ(), "DATA_DIR="+dataDir,
		"REMOTE_MARKETPLACE_RELEASES=file://"+m.dir, "REMOTE_MARKETPLACE_KEY="+m.key)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func manifestVersion(t *testing.T, dataDir, id string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dataDir, "app-packages", "applications", id, "application.json"))
	if err != nil {
		return ""
	}
	var manifest struct{ Version string }
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest.Version
}

func TestRestoreMarketplaceApplicationsKeepsInstalledVersions(t *testing.T) {
	m := newMarketplace(t)
	shipped := map[string]string{
		"browser": "0.6.7", "code-server": "13", "file-manager": "6",
		"hello-remote": "14", "scheduled-tasks": "5", "terminal": "4",
	}
	sums := map[string]string{}
	for id, version := range shipped {
		sums[id] = m.publish(t, id, version)
	}
	m.publish(t, "hello-remote", "15") // a later release must not be chosen
	m.sign(t, nil)

	dataDir := t.TempDir()
	installed(t, dataDir, "global.json", "hello-remote")
	installed(t, dataDir, "projects/p1.json", "terminal", "file-manager")
	installed(t, dataDir, "projects/p2.json")
	// An administrator already applied a later File Manager release.
	writeFile(t, filepath.Join(dataDir, "app-packages", "applications", "file-manager", "application.json"),
		`{"id":"file-manager","name":"File Manager","version":"7","scopes":["project"]}`)
	writeFile(t, filepath.Join(dataDir, "app-packages", "applications", "file-manager", "ui", "scripts", "main.js"), "export default () => {}\n")

	out, err := restore(t, m, dataDir)
	if err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
	for id, want := range map[string]string{
		"hello-remote": "14", "terminal": "4", "file-manager": "7",
		"browser": "", "code-server": "", "scheduled-tasks": "",
	} {
		if got := manifestVersion(t, dataDir, id); got != want {
			t.Errorf("%s: package version %q, want %q\n%s", id, got, want, out)
		}
	}

	store, err := containerapps.NewPackageStore(filepath.Join(dataDir, "app-packages"))
	if err != nil {
		t.Fatal(err)
	}
	registry, err := containerapps.NewRegistry(fstest.MapFS{"applications/README.md": &fstest.MapFile{}}, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"hello-remote", "terminal"} {
		app, ok := registry.Get(id)
		if !ok || app.Version != shipped[id] || app.Source != applications.SourceUploaded {
			t.Errorf("%s did not load from the package store at %s: %+v", id, shipped[id], app)
		}
	}
	for _, pkg := range registry.Packages() {
		if pkg.Error != "" {
			t.Errorf("package %s does not load: %s", pkg.ID, pkg.Error)
		}
		if pkg.ID == "hello-remote" && (pkg.SHA256 != sums["hello-remote"] || pkg.Filename != "hello-remote-14.zip" || pkg.Size == 0) {
			t.Errorf("hello-remote metadata does not describe the release: %+v", pkg.Package)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(dataDir, "app-packages", "staging")); len(entries) != 0 {
		t.Errorf("staging was left with %d entries", len(entries))
	}

	again, err := restore(t, m, dataDir)
	if err != nil || !strings.Contains(again, "hello-remote: already in the package store") {
		t.Fatalf("a second run must leave restored packages alone: %v\n%s", err, again)
	}
}

func TestRestoreMarketplaceApplicationsRefusesUntrustedReleases(t *testing.T) {
	for name, c := range map[string]struct {
		want    string
		prepare func(*marketplace)
	}{
		"bad signature": {"does not match its signature", func(m *marketplace) {
			m.publish(t, "terminal", "4")
			m.sign(t, func(data []byte) []byte { return append(data, ' ') })
		}},
		"checksum mismatch": {"does not match the marketplace checksum", func(m *marketplace) {
			m.publish(t, "terminal", "4")
			versions := m.index["terminal"].(map[string]any)["versions"].([]any)
			versions[0].(map[string]any)["sha256"] = strings.Repeat("0", 64)
			m.sign(t, nil)
		}},
		"version not published": {"terminal 4 is not published", func(m *marketplace) {
			m.publish(t, "terminal", "5")
			m.sign(t, nil)
		}},
		"archive holds another application": {"is not that application", func(m *marketplace) {
			sum := m.publish(t, "code-server", "4")
			m.index["terminal"] = map[string]any{"versions": []any{map[string]any{
				"version": "4", "sha256": sum,
				"url": "file://" + filepath.Join(m.dir, "code-server@4", "code-server-4.zip"),
			}}}
			m.sign(t, nil)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMarketplace(t)
			c.prepare(m)
			dataDir := t.TempDir()
			installed(t, dataDir, "projects/p1.json", "terminal")
			if out, err := restore(t, m, dataDir); err == nil || !strings.Contains(out, c.want) {
				t.Fatalf("restore must fail with %q, got %v:\n%s", c.want, err, out)
			}
			if _, err := os.Stat(filepath.Join(dataDir, "app-packages", "applications", "terminal")); !os.IsNotExist(err) {
				t.Fatalf("a refused release reached the package store: %v", err)
			}
		})
	}
}

func TestRestoreMarketplaceApplicationsDoesNothingOnAFreshServer(t *testing.T) {
	m := newMarketplace(t)
	// No index is published: a server with nothing installed must not need one.
	dataDir := t.TempDir()
	if out, err := restore(t, m, dataDir); err != nil {
		t.Fatalf("restore on a fresh server: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "app-packages")); !os.IsNotExist(err) {
		t.Fatalf("a fresh server gained a package store: %v", err)
	}
}
