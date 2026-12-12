package tests

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
)

// failingArchive fails partway through a download.
type failingArchive struct{}

// Read fails as a dropped connection would.
func (failingArchive) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// zipWith builds an archive from headers and their contents, in order. Unlike
// zipOf's map it can repeat a name and set a member's mode, for directory
// entries and links.
func zipWith(t *testing.T, members ...struct {
	header   *zip.FileHeader
	contents string
}) *bytes.Reader {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, member := range members {
		writer, err := archive.CreateHeader(member.header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(member.contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buffer.Bytes())
}

// member is one archive entry for zipWith.
func member(name string, mode fs.FileMode, contents string) struct {
	header   *zip.FileHeader
	contents string
} {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(mode)
	return struct {
		header   *zip.FileHeader
		contents string
	}{header, contents}
}

// An archive is refused, and nothing is left behind, when it is missing, fails
// mid-download, is not a ZIP, repeats a path, holds a link, has no manifest
// where one is expected, or carries an oversized manifest.
func TestPackageArchiveRejections(t *testing.T) {
	for _, tc := range []struct {
		name    string
		archive io.Reader
		want    string
	}{
		{"no archive", nil, "the archive is empty"},
		{"interrupted download", failingArchive{}, "download package: connection reset"},
		{"not a zip", strings.NewReader("plain text"), "not a readable ZIP archive"},
		{"a path twice", zipWith(t,
			member("application.json", 0o644, uploadedManifest),
			member("ui/scripts/main.js", 0o644, "a"),
			member("ui/scripts/main.js", 0o644, "b")), `"ui/scripts/main.js" appears twice`},
		{"a symlink", zipWith(t,
			member("application.json", 0o644, uploadedManifest),
			member("ui/link", fs.ModeSymlink|0o777, "/etc/passwd")), "a package may contain only regular files"},
		{"two top-level folders", zipOf(t, map[string]string{
			"one/application.json": uploadedManifest, "two/ui/scripts/main.js": "x"}), "no application.json found"},
		{"a loose file beside the folder", zipOf(t, map[string]string{
			"one/application.json": uploadedManifest, "README.md": "x"}), "no application.json found"},
		{"a folder without a manifest", zipOf(t, map[string]string{"one/ui/scripts/main.js": "x"}), "no application.json found"},
		{"an empty archive", zipOf(t, map[string]string{}), "no application.json found"},
		{"an oversized manifest", zipOf(t, map[string]string{
			"application.json": uploadedManifest + strings.Repeat(" ", applications.MaxManifestBytes)}), "larger than 256 KiB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry, _, root := newTestRegistry(t)
			_, err := registry.AddPackage(applications.PackageUpload{Archive: tc.archive})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("add = %v, want %q", err, tc.want)
			}
			for _, dir := range []string{applications.PackageApplicationsDir, applications.PackageStagingDir} {
				if entries, _ := os.ReadDir(filepath.Join(root, dir)); len(entries) != 0 {
					t.Fatalf("a rejected upload left %d entries in %s", len(entries), dir)
				}
			}
		})
	}
}

// Directory entries and archiver bookkeeping carry nothing and are dropped.
func TestPackageArchiveDropsDirectoryEntries(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	_, err := registry.AddPackage(applications.PackageUpload{Archive: zipWith(t,
		member("ui/", fs.ModeDir|0o755, ""),
		member("ui/scripts", fs.ModeDir|0o755, ""),
		member("application.json", 0o644, uploadedManifest),
		member("ui/scripts/main.js", 0o644, "export default () => {}\n"),
	)})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, ok := registry.Get("uploaded-app"); !ok {
		t.Fatal("the package did not join the catalog")
	}
}

// A marketplace release must be the application and version it was published
// as.
func TestReleaseMustMatchItsPublishedIdentity(t *testing.T) {
	archive, err := io.ReadAll(zipOf(t, uploadedPackage()))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archive)
	for _, tc := range []struct {
		name, id, version, want string
	}{
		{"another application", "other-app", "1.0.0", "release id mismatch"},
		{"another version", "uploaded-app", "9.9.9", "release version mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry, _, _ := newTestRegistry(t)
			_, err := registry.AddPackage(applications.PackageUpload{
				Archive: bytes.NewReader(archive), ReleaseID: tc.id, ReleaseVersion: tc.version,
				ExpectedSHA256: hex.EncodeToString(digest[:]),
			})
			if !errors.Is(err, applications.ErrPackageInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("add = %v, want %q", err, tc.want)
			}
		})
	}
}

// The listing shows every stored application directory, newest upload first
// and by id among equals, whatever its metadata says; anything else in the
// directory is not a package. Removing an id that cannot be one finds nothing.
func TestPackageListingOrderAndStrayEntries(t *testing.T) {
	root := t.TempDir()
	write := func(name, contents string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"older", "newer", "same-b", "same-a", "corrupt"} {
		write("applications/"+id+"/application.json", `{"id":"`+id+`","name":"`+id+`","version":"1","scopes":["global"]}`)
		write("applications/"+id+"/ui/scripts/main.js", "export default () => {}\n")
	}
	write("meta/older.json", `{"uploadedAt": 100}`)
	write("meta/newer.json", `{"uploadedAt": 200}`)
	write("meta/same-a.json", `{"uploadedAt": 50}`)
	write("meta/same-b.json", `{"uploadedAt": 50}`)
	write("meta/corrupt.json", `{`)
	write("applications/stray.txt", "not a package\n")
	write("applications/Not_An_ID/application.json", "{}")
	// A crashed upload's leftovers are cleared when the store opens.
	write("staging/upload-crashed/contents/application.json", "{}")

	store, err := storage.NewPackageStore(root, service.CatalogPackageReader{})
	if err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, applications.PackageStagingDir)); len(entries) != 0 {
		t.Errorf("staging kept %d entries across a restart", len(entries))
	}
	var ids []string
	for _, pkg := range store.List() {
		ids = append(ids, pkg.ID)
		if pkg.ID == "corrupt" && pkg.Name != "corrupt" {
			t.Errorf("package with unreadable metadata = %+v, want it named by its id", pkg)
		}
	}
	if got := strings.Join(ids, ","); got != "newer,older,same-a,same-b,corrupt" {
		t.Errorf("listing = %s", got)
	}
	if err := store.Remove("../escape"); !errors.Is(err, applications.ErrPackageNotFound) {
		t.Errorf("remove ../escape = %v, want not found", err)
	}
}

// A store whose directory cannot be created, or whose staging area vanished
// under it, reports that instead of accepting uploads.
func TestPackageStoreReportsAnUnusableDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.NewPackageStore(file, service.CatalogPackageReader{}); err == nil || !strings.Contains(err.Error(), "prepare package store") {
		t.Fatalf("open on a file = %v", err)
	}

	registry, _, root := newTestRegistry(t)
	if err := os.RemoveAll(filepath.Join(root, applications.PackageStagingDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.AddPackage(applications.PackageUpload{Archive: zipOf(t, uploadedPackage())}); err == nil ||
		!strings.Contains(err.Error(), "stage package") {
		t.Fatalf("add without staging = %v", err)
	}
}
