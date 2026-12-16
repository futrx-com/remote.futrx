package tests

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

func writeBinaryFixture(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func binaryDigest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func TestBinaryAdmissionRefusals(t *testing.T) {
	catalog, _, _ := newTestRegistry(t)
	for tc, want := range map[string]string{
		"unsigned": "invalid binary release",
		"marker":   "verified binary release",
		"size":     "size mismatch",
		"checksum": "checksum",
		"target":   "incompatible target",
		"source":   "backend source",
		"missing":  "bin",
		"extra":    "executable set",
		"command":  "invalid command",
		"elf":      "bin/host",
		"version":  "invalid binary release",
	} {
		t.Run(tc, func(t *testing.T) {
			files := map[string]string{"application.json": uploadedManifest, "bin/host": "invalid"}
			b := &applications.BinaryRelease{Target: runtime.GOOS + "/" + runtime.GOARCH, Host: true}
			switch tc {
			case "marker":
				files[applications.BinaryMarkerFile] = "{}"
			case "source":
				files["backend/main.go"] = "package main"
			case "missing":
				delete(files, "bin/host")
			case "extra":
				files["bin/other"] = "unexpected"
			case "command":
				b.Commands = []string{"../bad"}
			case "target":
				b.Target = "linux/other"
			}
			archive, err := io.ReadAll(zipOf(t, files))
			if err != nil {
				t.Fatal(err)
			}
			b.Size = int64(len(archive))
			upload := applications.PackageUpload{
				Archive: bytes.NewReader(archive), Binary: b, ExpectedSHA256: binaryDigest(archive),
				ReleaseID: "uploaded-app", ReleaseVersion: "1.0.0",
			}
			switch tc {
			case "unsigned":
				upload.ReleaseID = ""
			case "marker":
				upload.Binary = nil
			case "size":
				b.Size--
			case "checksum":
				upload.ExpectedSHA256 = "bad"
			case "version":
				upload.ReleaseVersion = ""
			}
			if _, err := catalog.AddPackage(upload); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
			if _, ok := catalog.Get("uploaded-app"); ok {
				t.Fatal("failed package became available")
			}
		})
	}
}

func staticBackendFixture(t *testing.T) []byte {
	t.Helper()
	if testing.Short() || runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		t.Skip("builds a static Linux fixture")
	}
	build := t.TempDir()
	writeBinaryFixture(t, build, "main.go", []byte(hostTestBackendSource))
	executable := filepath.Join(build, "host")
	cmd := exec.CommandContext(t.Context(), catalogGoTool(t), "build", "-trimpath", "-ldflags=-s -w", "-o", executable, filepath.Join(build, "main.go"))
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v %s", err, out)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSignedBinaryLifecycle(t *testing.T) {
	data := staticBackendFixture(t)
	files := map[string]string{
		"application.json":     strings.Replace(uploadedManifest, `"id":`, `"backend":{"access":"admin"},"preinstall":"infra/preinstall.sh","uninstall":"infra/uninstall.sh","id":`, 1),
		"infra/uninstall.sh":   "true",
		"infra/preinstall.sh":  "touch before",
		"infra/install.sh":     "test -e before && printf '%s' \"$APP_BUILD_VERSION\" > after",
		"bin/host":             string(data),
		"bin/container/sample": string(data),
	}
	archive, err := io.ReadAll(zipOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	client := distributionFixture(t, archive, []string{"sample"}, "install")
	catalog, store, root := newTestRegistry(t)
	svc := svcMarketplaceService(catalog, &svcFakeStore{}, nil, catalog, client)
	if _, err := svcApply(t, svc, "uploaded-app", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	catalog, err = service.NewCatalog(fixtureCatalog(), store)
	if err != nil {
		t.Fatal(err)
	}
	app, ok := catalog.Get("uploaded-app")
	if !ok || app.Backend == nil || app.Backend.Access != "admin" || app.Container == nil {
		t.Fatal("lost package capabilities")
	}
	// A caller inspecting a program must not change what the host or
	// installer receives on the next read.
	for name, read := range map[string]func(string) ([]byte, bool){
		"host":      catalog.BackendBinary,
		"install":   catalog.Script,
		"uninstall": catalog.UninstallScript,
	} {
		first, ok := read(app.ID)
		if !ok || len(first) == 0 {
			t.Fatalf("missing %s program", name)
		}
		want := first[0]
		first[0] ^= 0xff
		if next, ok := read(app.ID); !ok || len(next) == 0 || next[0] != want {
			t.Fatalf("caller changed the catalog's %s program", name)
		}
	}
	hostDir := t.TempDir()
	host := backendhost.New(hostDir, catalog, backendhost.Options{GoTool: "/no/go/tool"})
	defer host.Shutdown()
	spec := hostInstance(app.ID, "sample-instance")
	if _, err := host.Ensure(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	runner := &managedRunner{newFakeRunner("project"), t.TempDir()}
	if err := os.Mkdir(runner.root+"/bin", 0755); err != nil {
		t.Fatal(err)
	}
	installer := containerinstall.New(runner, catalog, nil)
	project := service.InstallSpec{Application: app, Instance: applications.Instance{ApplicationID: app.ID, Scope: applications.ScopeProject, ContainerName: "project"}}
	if err := installer.Install(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string][]byte{
		"bin/sample":                  data,
		"after":                       []byte(app.Container.BuildVersion),
		"receipts/uploaded-app.build": []byte(app.Container.BuildVersion + "\n"),
	} {
		got, err := os.ReadFile(filepath.Join(runner.root, file))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("incorrect %s: %v", file, err)
		}
	}
	writeBinaryFixture(t, runner.root+"/bin", "sample", []byte("replacement"))
	if err := installer.Install(t.Context(), project); err == nil || !strings.Contains(err.Error(), "Managed file conflict at "+runner.root+"/bin/sample") {
		t.Fatalf("reinstall over a modified command: %v", err)
	}
	for range 2 {
		if err := installer.Uninstall(t.Context(), project); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"receipts/uploaded-app.commands", "receipts/uploaded-app.build", "bin/sample"} {
		if _, err := os.Lstat(filepath.Join(runner.root, file)); !os.IsNotExist(err) {
			t.Fatalf("left behind %s: %v", file, err)
		}
	}
	// Failed replacement must leave the working copy untouched.
	// Change the ELF machine type while keeping an otherwise valid executable.
	wrongMachine := bytes.Clone(data)
	wrongMachine[18], wrongMachine[19] = 0, 0
	files["bin/host"] = string(wrongMachine)
	broken, err := io.ReadAll(zipOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	replacement := applications.PackageUpload{
		Archive: bytes.NewReader(broken), ReleaseID: app.ID, ReleaseVersion: app.Version,
		ExpectedSHA256: binaryDigest(broken),
		Binary: &applications.BinaryRelease{
			Target: "linux/" + runtime.GOARCH, Host: true, Commands: []string{"sample"}, Size: int64(len(broken)),
		},
	}
	if _, err := catalog.AddPackage(replacement); err == nil || !strings.Contains(err.Error(), "incompatible ELF") {
		t.Fatalf("wrong architecture: %v", err)
	}
	if err := catalog.Reload(); err != nil {
		t.Fatal(err)
	}
	if _, ok := catalog.Get(app.ID); !ok {
		t.Fatal("lost previous package")
	}
	other := app.ID + "-extra-" + strings.Repeat("a", 64)
	writeBinaryFixture(t, filepath.Join(hostDir, "bin"), other, []byte("unrelated"))
	removal := service.New(catalog, &svcFakeStore{}, nil, nil, nil, service.WithPackageCatalog(catalog), service.WithBackendHost(host))
	defer removal.Close()
	if _, err := removal.RemovePackage(t.Context(), service.RemovePackageRequest{ID: app.ID}); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(filepath.Join(hostDir, "bin")); err != nil || len(files) != 1 || files[0].Name() != other {
		t.Fatalf("unexpected cache: %v %v", files, err)
	}
	if _, err := svcApply(t, svcMarketplaceService(catalog, &svcFakeStore{}, nil, catalog, client), "uploaded-app", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	writeBinaryFixture(t, filepath.Join(root, applications.PackageApplicationsDir, app.ID, "bin"), "host", []byte("changed"))
	if err := catalog.Reload(); err != nil {
		t.Fatal(err)
	}
	if _, ok := catalog.Get(app.ID); ok {
		t.Fatal("modified host admitted on reload")
	}
}

func TestRuntimeRequiresBinaryOnAdmissionAndReload(t *testing.T) {
	data := t.TempDir()
	catalog, err := service.OpenCatalog(service.EmbeddedCatalog(), data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.AddPackage(applications.PackageUpload{Archive: zipOf(t, uploadedPackage())}); err == nil || !strings.Contains(err.Error(), "precompiled") {
		t.Fatal(err)
	}
	root := filepath.Join(data, "app-packages", "applications", "uploaded-app")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	writeBinaryFixture(t, root, "application.json", []byte(uploadedManifest))
	if err := catalog.Reload(); err != nil {
		t.Fatal(err)
	}
	if _, ok := catalog.Get("uploaded-app"); ok {
		t.Fatal("unverified app in runtime catalog")
	}
	if stored := catalog.Packages(); len(stored) != 1 || !strings.Contains(stored[0].Error, "offline host migration") {
		t.Fatal(stored)
	}
}
