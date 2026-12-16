package tests

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
)

// zipOf builds an archive from a name -> content map.
func zipOf(t *testing.T, files map[string]string) *bytes.Reader {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range files {
		writer, err := archive.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	return bytes.NewReader(buffer.Bytes())
}

// uploadedManifest is the manifest for source fixtures in storage tests.
const uploadedManifest = `{
	"id": "uploaded-app",
	"name": "Uploaded App",
	"version": "1.0.0",
	"scopes": ["global", "project"]
}`

// uploadedPackage provides a UI-only development fixture.
func uploadedPackage() map[string]string {
	return map[string]string{
		"application.json":    uploadedManifest,
		"ui/scripts/main.js":  "export default () => {}\n",
		"ui/style/app.css":    ".app{}\n",
		"ui/views/panel.html": "<p>panel</p>\n",
	}
}

// newTestRegistry builds a registry over the fixture catalog and an empty
// package store rooted in a temporary directory, returning both.
func newTestRegistry(t *testing.T) (*service.Catalog, *storage.PackageStore, string) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.NewPackageStore(root, service.CatalogPackageReader{})
	if err != nil {
		t.Fatalf("new package store: %v", err)
	}
	registry, err := service.NewCatalog(fixtureCatalog(), store)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	return registry, store, root
}

// upload adds a fixture directly to the development catalog.
func upload(t *testing.T, r *service.Catalog, files map[string]string) applications.Package {
	t.Helper()
	pkg, err := r.AddPackage(applications.PackageUpload{
		Filename: "app.zip",
		Archive:  zipOf(t, files),
		Actor:    "admin@example.com",
	})
	if err != nil {
		t.Fatalf("install package: %v", err)
	}
	if pkg.Replaced {
		t.Fatal("first upload was reported as a replacement")
	}
	return pkg.Package
}

func TestAddPackageJoinsTheCatalog(t *testing.T) {
	registry, _, _ := newTestRegistry(t)

	pkg := upload(t, registry, uploadedPackage())
	if pkg.ID != "uploaded-app" || pkg.Name != "Uploaded App" || pkg.Version != "1.0.0" {
		t.Fatalf("unexpected package metadata: %+v", pkg)
	}
	if pkg.UploadedBy != "admin@example.com" || pkg.UploadedAt == 0 || pkg.Size == 0 {
		t.Fatalf("upload provenance not recorded: %+v", pkg)
	}

	application, ok := registry.Get("uploaded-app")
	if !ok {
		t.Fatal("uploaded application is not in the catalog")
	}
	if application.Source != applications.SourceUploaded {
		t.Fatalf("source = %q, want %q", application.Source, applications.SourceUploaded)
	}
	if application.UI == nil || application.UI.Entry != "scripts/main.js" {
		t.Fatalf("ui not discovered: %+v", application.UI)
	}
	// The sorted catalog retains all base entries.
	found := false
	for _, entry := range registry.List() {
		if entry.ID == "uploaded-app" {
			found = true
		}
	}
	if !found {
		t.Fatal("List() omits the uploaded application")
	}
	if _, ok := registry.Get(fixtureService); !ok {
		t.Fatal("built-in application disappeared after an upload")
	}
}

func TestUploadedApplicationServesItsOwnAssets(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	upload(t, registry, uploadedPackage())

	asset, ok := registry.UIAsset("uploaded-app", "scripts/main.js")
	if !ok || !strings.Contains(string(asset), "export default") {
		t.Fatalf("UIAsset = %q, %v", asset, ok)
	}
	// Asset paths must stay inside the stored package’s ui/ directory.
	if _, ok := registry.UIAsset("uploaded-app", "../application.json"); ok {
		t.Fatal("UIAsset escaped the application's ui/ directory")
	}
}

func TestUploadedBackendSourceComesFromThePackage(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	upload(t, registry, map[string]string{
		"application.json": `{
			"id": "uploaded-backend",
			"name": "Uploaded Backend",
			"version": "1.0.0",
			"scopes": ["global"]
		}`,
		"backend/main.go": "package main\n\nfunc main() {}\n",
	})

	source, ok := registry.BackendSource("uploaded-backend")
	if !ok {
		t.Fatal("BackendSource not available for the uploaded application")
	}
	data, err := fs.ReadFile(source, "main.go")
	if err != nil || !strings.Contains(string(data), "package main") {
		t.Fatalf("backend source = %q, %v", data, err)
	}
}

func TestUploadedBackendSourceIncludesLifecycleAndExcludesContainer(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	upload(t, registry, map[string]string{
		"application.json": `{
			"id": "uploaded-lifecycle",
			"name": "Uploaded Lifecycle",
			"version": "1.0.0",
			"scopes": ["global"]
		}`,
		"backend/main.go": `package main

import _ "futrx.local/catalog/applications/uploaded-lifecycle/backend/lifecycle"

func main() {}
`,
		"backend/api/api.go":          "package api\n",
		"backend/lifecycle/events.go": "package lifecycle\n\nconst Event = \"greeted\"\n",
		"backend/container/main.go":   "package main\n\nfunc main() {}\n",
		"backend/container/go.mod":    "module example.com/container\n",
	})

	source, ok := registry.BackendSource("uploaded-lifecycle")
	if !ok {
		t.Fatal("BackendSource not available for the uploaded application")
	}
	for _, name := range []string{"main.go", "api/api.go", "lifecycle/events.go"} {
		if _, err := fs.Stat(source, name); err != nil {
			t.Errorf("host source is missing %s: %v", name, err)
		}
	}
	for _, name := range []string{"container", "container/main.go", "container/go.mod"} {
		if _, err := fs.Stat(source, name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("container source %s is visible to the host compiler: %v", name, err)
		}
	}
}

func TestUploadedBackendRejectsLifecycleModuleFile(t *testing.T) {
	registry, _, root := newTestRegistry(t)
	_, err := registry.AddPackage(applications.PackageUpload{Archive: zipOf(t, map[string]string{
		"application.json": `{
			"id": "uploaded-lifecycle-module",
			"name": "Uploaded Lifecycle Module",
			"version": "1.0.0",
			"scopes": ["global"]
		}`,
		"backend/main.go":             "package main\n\nfunc main() {}\n",
		"backend/lifecycle/events.go": "package lifecycle\n",
		"backend/lifecycle/go.mod":    "module example.com/lifecycle\n",
	})})
	if !errors.Is(err, applications.ErrPackageInvalid) {
		t.Fatalf("err = %v, want %v", err, applications.ErrPackageInvalid)
	}
	if err == nil || !strings.Contains(err.Error(), "backend/lifecycle/go.mod") {
		t.Fatalf("err = %v, want lifecycle module path", err)
	}
	entries, readErr := os.ReadDir(filepath.Join(root, applications.PackageApplicationsDir))
	if readErr != nil {
		t.Fatalf("read committed packages: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("rejected upload left %d committed directories", len(entries))
	}
}

func TestUploadedServiceCarriesItsInstallScript(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	upload(t, registry, map[string]string{
		"application.json": `{
			"id": "uploaded-service",
			"name": "Uploaded Service",
			"version": "1.0.0",
			"scopes": ["global"],
			"port": {"internal": 6000},
			"service": {"name": "uploaded", "command": ["/usr/local/bin/uploaded"]}
		}`,
		"infra/install.sh": "#!/usr/bin/env bash\necho uploaded\n",
	})

	script, ok := registry.Script("uploaded-service")
	if !ok || !strings.Contains(string(script), "echo uploaded") {
		t.Fatalf("Script = %q, %v", script, ok)
	}
}

func TestPackageArchiveMayWrapItsFilesInOneFolder(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	// What a desktop "compress this folder" produces, plus the bookkeeping
	// files macOS adds to the archive.
	upload(t, registry, map[string]string{
		"my-app/application.json":      uploadedManifest,
		"my-app/ui/scripts/main.js":    "export default () => {}\n",
		"my-app/.DS_Store":             "junk",
		"__MACOSX/my-app/._image.json": "junk",
	})

	if _, ok := registry.Get("uploaded-app"); !ok {
		t.Fatal("wrapped archive did not install")
	}
}

func TestPackageIsRejectedWhenItCannotBecomeAnApplication(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  error
	}{
		{
			name:  "no manifest",
			files: map[string]string{"ui/scripts/main.js": "x"},
			want:  applications.ErrPackageInvalid,
		},
		{
			name:  "manifest is not json",
			files: map[string]string{"application.json": "{"},
			want:  applications.ErrPackageInvalid,
		},
		{
			name:  "manifest declares no id",
			files: map[string]string{"application.json": `{"name": "X", "scopes": ["global"]}`},
			want:  applications.ErrPackageInvalid,
		},
		{
			name:  "id is not a safe directory name",
			files: map[string]string{"application.json": `{"id": "../escape", "name": "X", "scopes": ["global"]}`},
			want:  applications.ErrPackageInvalid,
		},
		{
			name: "escaping member path",
			files: map[string]string{
				"application.json": uploadedManifest,
				"../outside.txt":   "x",
			},
			want: applications.ErrPackageInvalid,
		},
		{
			name: "application.json fails catalog validation",
			files: map[string]string{
				"application.json": `{"id": "broken", "name": "Broken", "scopes": ["nowhere"]}`,
			},
			want: applications.ErrPackageInvalid,
		},
		{
			name: "package has no capability directory",
			files: map[string]string{
				"application.json": `{"id": "hollow", "name": "Hollow", "scopes": ["global"]}`,
			},
			want: applications.ErrPackageInvalid,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			registry, _, root := newTestRegistry(t)
			_, err := registry.AddPackage(applications.PackageUpload{Archive: zipOf(t, testCase.files)})
			if !errors.Is(err, testCase.want) {
				t.Fatalf("err = %v, want %v", err, testCase.want)
			}
			// A rejected archive writes nothing into the committed catalog.
			entries, _ := os.ReadDir(filepath.Join(root, applications.PackageApplicationsDir))
			if len(entries) != 0 {
				t.Fatalf("a rejected upload left %d directories behind", len(entries))
			}
		})
	}
}

func TestPackageCannotShadowABuiltInApplication(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	_, err := registry.AddPackage(applications.PackageUpload{Archive: zipOf(t, map[string]string{
		"application.json": `{
			"id": "` + fixtureUI + `",
			"name": "Impostor",
			"scopes": ["global"]
		}`,
		"ui/scripts/main.js": "export default () => {}\n",
	})})
	if !errors.Is(err, applications.ErrPackageReserved) {
		t.Fatalf("err = %v, want %v", err, applications.ErrPackageReserved)
	}
	if application, _ := registry.Get(fixtureUI); application.Source != applications.SourceBuiltin {
		t.Fatalf("built-in application was replaced: %+v", application)
	}
}

func TestPackageListScopesAreIndependent(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	pkg := upload(t, registry, uploadedPackage())

	listed := registry.Packages()
	listed[0].Scopes[0] = applications.ScopeProject

	app, _ := registry.Get(pkg.ID)
	if app.Scopes[0] != applications.ScopeGlobal {
		t.Errorf("changing package scopes changed Get to %v", app.Scopes)
	}
	if scopes := registry.Packages()[0].Scopes; scopes[0] != applications.ScopeGlobal {
		t.Errorf("changing package scopes changed Packages to %v", scopes)
	}
}

func TestUploadingAgainReplacesTheStoredPackage(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	pkg := upload(t, registry, uploadedPackage())
	before, _ := registry.Get(pkg.ID)

	next := uploadedPackage()
	next["application.json"] = strings.Replace(uploadedManifest, `"1.0.0"`, `"2.0.0"`, 1)
	next["ui/scripts/main.js"] = "export default () => 2;\n"
	delete(next, "ui/views/panel.html")
	mutation, err := registry.AddPackage(applications.PackageUpload{Archive: zipOf(t, next)})
	if err != nil {
		t.Fatalf("replace package: %v", err)
	}
	if !mutation.Replaced {
		t.Fatal("replacement was reported as a first addition")
	}

	application, _ := registry.Get("uploaded-app")
	if application.Version != "2.0.0" {
		t.Fatalf("version = %q, want 2.0.0", application.Version)
	}
	if before.Version != "1.0.0" || before.UI.Views["panel"] == "" {
		t.Fatal("replacement changed previously returned metadata")
	}
	if got := registry.Packages()[0].Version; got != application.Version {
		t.Fatalf("Packages returned version %q after replacement", got)
	}
	list := registry.List()
	i := slices.IndexFunc(list, func(app service.Application) bool { return app.ID == pkg.ID })
	if i < 0 || list[i].Version != application.Version {
		t.Fatal("List did not return the replacement version")
	}
	if _, ok := application.UI.Views["panel"]; ok {
		t.Fatal("a view the new package dropped is still in the catalog")
	}
	asset, _ := registry.UIAsset("uploaded-app", "scripts/main.js")
	if !strings.Contains(string(asset), "() => 2") {
		t.Fatalf("stale asset served after replacement: %q", asset)
	}
	if packages := registry.Packages(); len(packages) != 1 {
		t.Fatalf("replacing produced %d packages, want 1", len(packages))
	}
}

func TestFailedReplacementLeavesThePreviousPackageInstalled(t *testing.T) {
	registry, _, _ := newTestRegistry(t)
	upload(t, registry, uploadedPackage())

	_, err := registry.AddPackage(applications.PackageUpload{Archive: zipOf(t, map[string]string{
		"application.json": `{"id": "uploaded-app", "name": "Broken", "scopes": ["global"]}`,
	})})
	if !errors.Is(err, applications.ErrPackageInvalid) {
		t.Fatalf("err = %v, want %v", err, applications.ErrPackageInvalid)
	}
	application, ok := registry.Get("uploaded-app")
	if !ok || application.Version != "1.0.0" || application.UI == nil {
		t.Fatalf("the working package did not survive a failed replacement: %+v", application)
	}
}

func TestRemovePackageDropsItFromTheCatalog(t *testing.T) {
	registry, _, root := newTestRegistry(t)
	upload(t, registry, uploadedPackage())

	if err := registry.RemovePackage("uploaded-app"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, ok := registry.Get("uploaded-app"); ok {
		t.Fatal("removed application is still in the catalog")
	}
	if len(registry.Packages()) != 0 {
		t.Fatal("removed package is still listed")
	}
	if _, err := os.Stat(filepath.Join(root, applications.PackageApplicationsDir, "uploaded-app")); !os.IsNotExist(err) {
		t.Fatalf("package files survived removal: %v", err)
	}
	if err := registry.RemovePackage("uploaded-app"); !errors.Is(err, applications.ErrPackageNotFound) {
		t.Fatalf("second remove err = %v, want %v", err, applications.ErrPackageNotFound)
	}
	if err := registry.RemovePackage(fixtureUI); !errors.Is(err, applications.ErrPackageReserved) {
		t.Fatalf("removing a built-in err = %v, want %v", err, applications.ErrPackageReserved)
	}
}

// Reopening the same store should preserve package metadata and files across
// server restarts.
func TestUploadedPackagesSurviveARestart(t *testing.T) {
	registry, _, root := newTestRegistry(t)
	upload(t, registry, uploadedPackage())

	reopened, err := storage.NewPackageStore(root, service.CatalogPackageReader{})
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	restarted, err := service.NewCatalog(fixtureCatalog(), reopened)
	if err != nil {
		t.Fatalf("restart registry: %v", err)
	}
	application, ok := restarted.Get("uploaded-app")
	if !ok || application.Source != applications.SourceUploaded {
		t.Fatalf("uploaded application did not survive a restart: %+v", application)
	}
	packages := restarted.Packages()
	if len(packages) != 1 || packages[0].UploadedBy != "admin@example.com" {
		t.Fatalf("package provenance did not survive a restart: %+v", packages)
	}
}

// A package written against a different version of the server must not be able
// to stop the server from starting: it is skipped, and the reason is reported.
func TestUnloadablePackageIsReportedRatherThanFatal(t *testing.T) {
	registry, _, root := newTestRegistry(t)
	upload(t, registry, uploadedPackage())
	if err := os.WriteFile(
		filepath.Join(root, applications.PackageApplicationsDir, "uploaded-app", "application.json"),
		[]byte(`{"id": "uploaded-app", "name": "X", "version": "1.0.0", "scopes": ["from-the-future"]}`),
		0o600,
	); err != nil {
		t.Fatalf("corrupt package: %v", err)
	}

	restarted, err := service.NewCatalog(fixtureCatalog(), mustStore(t, root))
	if err != nil {
		t.Fatalf("a broken package must not fail the load: %v", err)
	}
	if _, ok := restarted.Get("uploaded-app"); ok {
		t.Fatal("a package that does not load must not appear in the catalog")
	}
	if _, ok := restarted.Get(fixtureService); !ok {
		t.Fatal("a broken package took the built-in catalog down with it")
	}
	packages := restarted.Packages()
	if len(packages) != 1 || packages[0].Error == "" {
		t.Fatalf("broken package not reported: %+v", packages)
	}
	if !strings.Contains(packages[0].Error, "from-the-future") {
		t.Fatalf("reported reason does not say what is wrong: %q", packages[0].Error)
	}
}

// mustStore opens the package store at root.
func mustStore(t *testing.T, root string) *storage.PackageStore {
	t.Helper()
	store, err := storage.NewPackageStore(root, service.CatalogPackageReader{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return store
}

func TestRegistryWithoutAPackageStoreRefusesUploads(t *testing.T) {
	registry, err := service.NewCatalog(fixtureCatalog(), nil)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	if _, err := registry.AddPackage(applications.PackageUpload{Archive: strings.NewReader("x")}); !errors.Is(
		err, applications.ErrPackagesUnavailable,
	) {
		t.Fatalf("err = %v, want %v", err, applications.ErrPackagesUnavailable)
	}
	if registry.Packages() != nil {
		t.Fatal("a registry with no store must list no packages")
	}
	for _, application := range registry.List() {
		if application.Source != applications.SourceBuiltin {
			t.Fatalf("%s: source = %q, want builtin", application.ID, application.Source)
		}
	}
}

func TestPackageFilesAreNotWrittenExecutable(t *testing.T) {
	registry, _, root := newTestRegistry(t)
	upload(t, registry, map[string]string{
		"application.json": `{
			"id": "uploaded-service",
			"name": "Uploaded Service",
			"version": "1.0.0",
			"scopes": ["global"],
			"port": {"internal": 6000},
			"service": {"name": "uploaded", "command": ["/usr/local/bin/uploaded"]}
		}`,
		"infra/install.sh": "#!/usr/bin/env bash\n",
	})
	info, err := os.Stat(filepath.Join(root, applications.PackageApplicationsDir, "uploaded-service", "infra", "install.sh"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm()&0o111 != 0 {
		t.Fatalf("mode = %v, want no execute bits", info.Mode().Perm())
	}
}

// A base catalog can supersede an existing fixture. Keep the hidden package
// removable without disturbing instances served by the base entry.
func TestPackageSupersededByABuiltInApplicationCanStillBeRemoved(t *testing.T) {
	root := t.TempDir()
	store := mustStore(t, root)

	// First populate a store with no conflicting base entry.
	before, err := service.NewCatalog(fixtureCatalog(), store)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	upload(t, before, uploadedPackage())

	// Reopen the same store with a base fixture that now defines this ID.
	catalog := fixtureCatalog()
	catalog["applications/uploaded-app/application.json"] = &fstest.MapFile{Data: []byte(`{
		"name": "Uploaded App",
		"version": "2.0.0",
		"scopes": ["global", "project"]
	}`)}
	catalog["applications/uploaded-app/ui/scripts/main.js"] = &fstest.MapFile{
		Data: []byte("export default () => {}\n"),
	}
	after, err := service.NewCatalog(catalog, store)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}

	application, ok := after.Get("uploaded-app")
	if !ok || application.Source != applications.SourceBuiltin || application.Version != "2.0.0" {
		t.Fatalf("the built-in application is not what the catalog serves: %+v", application)
	}
	stored := after.Packages()
	if len(stored) != 1 || !strings.Contains(stored[0].Error, applications.ErrPackageSuperseded.Error()) {
		t.Fatalf("the stored package is not reported as superseded: %+v", stored)
	}

	if err := after.RemovePackage("uploaded-app"); err != nil {
		t.Fatalf("remove superseded package: %v", err)
	}
	if remaining := after.Packages(); len(remaining) != 0 {
		t.Fatalf("the files survived the removal: %+v", remaining)
	}
	if application, ok := after.Get("uploaded-app"); !ok || application.Source != applications.SourceBuiltin {
		t.Fatalf("removing the shadowed package took the built-in application with it: %+v", application)
	}

	// Removing a base-only entry must fail.
	if err := after.RemovePackage(fixtureUI); !errors.Is(err, applications.ErrPackageReserved) {
		t.Fatalf("RemovePackage(%q) err = %v, want %v", fixtureUI, err, applications.ErrPackageReserved)
	}
}

func TestMarketplaceOverrideSurvivesRestartAndReservesBuiltinID(t *testing.T) {
	registry, store, _ := newTestRegistry(t)
	originalCount := len(registry.List())
	files := map[string]string{"application.json": `{"id":"fixture-service","name":"Updated Service","version":"2","scopes":["global"]}`, "._remote-marketplace-replaces": `["1.0.0"]`}
	files["ui/scripts/main.js"] = "export default () => {}"
	archive, err := io.ReadAll(zipOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	plain := applications.PackageUpload{Filename: "update.zip", Archive: bytes.NewReader(archive)}
	if _, err := registry.AddPackage(plain); !errors.Is(err, applications.ErrPackageReserved) {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archive)
	release := plain
	release.Archive = bytes.NewReader(archive)
	release.ReleaseID = fixtureService
	release.ReleaseVersion = "2"
	release.ExpectedSHA256 = hex.EncodeToString(digest[:])
	release.Predecessors = []string{"1.0.0"}
	mutation, err := registry.AddPackage(release)
	if err != nil || !mutation.Replaced {
		t.Fatalf("override: %+v, %v", mutation, err)
	}
	restarted, err := service.NewCatalog(fixtureCatalog(), store)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := restarted.Get(fixtureService)
	if got.Version != "2" || len(restarted.List()) != originalCount {
		t.Fatalf("catalog after restart: %+v", restarted.List())
	}
	plain.Archive = bytes.NewReader(archive)
	if _, err := restarted.AddPackage(plain); !errors.Is(err, applications.ErrPackageReserved) {
		t.Fatal(err)
	}
}

func TestRejectedReleaseLeavesNoStagingFiles(t *testing.T) {
	registry, _, root := newTestRegistry(t)
	_, err := registry.AddPackage(applications.PackageUpload{Archive: strings.NewReader("changed"), ReleaseID: "fixture-service", ExpectedSHA256: strings.Repeat("0", 64)})
	if !errors.Is(err, applications.ErrPackageInvalid) || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected checksum rejection before extracting, got %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, applications.PackageStagingDir))
	if err != nil || len(entries) != 0 {
		t.Fatalf("staging after failed verification: %v, %v", entries, err)
	}
}

func TestPackageDiskSpaceAdmission(t *testing.T) {
	registry, _, root := newTestRegistry(t)
	input := zipOf(t, uploadedPackage())
	_, err := registry.AddPackage(applications.PackageUpload{Archive: input, ContentLength: math.MaxInt64})
	if !errors.Is(err, syscall.ENOSPC) || int64(input.Len()) != input.Size() {
		t.Fatalf("expected insufficient space before download, got %v", err)
	}

	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	if _, err := archive.CreateRaw(&zip.FileHeader{Name: "huge", UncompressedSize64: math.MaxUint64}); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = registry.AddPackage(applications.PackageUpload{Archive: &buffer})
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("expected insufficient extraction space, got %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, applications.PackageStagingDir))
	if err != nil || len(entries) != 0 {
		t.Fatalf("staging after disk space rejection: %v, %v", entries, err)
	}
}
