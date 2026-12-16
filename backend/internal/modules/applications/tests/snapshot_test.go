package tests

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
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
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

func snapshotWrite(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func snapshotDigest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func snapshotClient(t *testing.T, dir string, archive []byte, change func(string) string) *marketplace.Snapshot {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	key := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pk})
	var rows []string
	for _, arch := range []string{"amd64", "arm64"} {
		name := "uploaded-app@1.0.0-linux-" + arch + ".zip"
		rows = append(rows, fmt.Sprintf(`{"id":"uploaded-app","target":"linux/%s","file":%q,"size":%d,"sha256":%q}`, arch, name, len(archive), snapshotDigest(archive)))
		if arch == runtime.GOARCH {
			snapshotWrite(t, dir, name, archive)
		}
	}
	index := `{"format":"remote-private-staging/v1","plan":{"apps":[{"id":"uploaded-app","version":"1.0.0","host":true,"commands":["sample"]}]},"archives":[` + strings.Join(rows, ",") + `]}`
	if change != nil {
		index = change(index)
	}
	data := []byte(index)
	snapshotWrite(t, dir, "index.json", data)
	snapshotWrite(t, dir, "index.json.sig", []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, data))))
	return marketplace.NewSnapshot(dir, snapshotDigest(data), key)
}

func TestSnapshotVerification(t *testing.T) {
	for _, bad := range []string{"remote-private-staging/v1", "linux/arm64", "uploaded-app@1.0.0-linux-amd64.zip", "1.0.0"} {
		client := snapshotClient(t, t.TempDir(), []byte("zip"), func(s string) string { return strings.Replace(s, bad, "../invalid", 1) })
		if _, err := client.Entries(t.Context()); err == nil {
			t.Fatalf("accepted malformed %q", bad)
		}
	}
	dir := t.TempDir()
	client := snapshotClient(t, dir, []byte("zip"), nil)
	snapshotWrite(t, dir, "index.json.sig", []byte("invalid"))
	if _, err := client.Entries(t.Context()); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("signature: %v", err)
	}
	snapshotWrite(t, dir, "index.json", []byte("{}"))
	if _, err := client.Entries(t.Context()); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("pin: %v", err)
	}
}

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
				Archive: bytes.NewReader(archive), Binary: b, ExpectedSHA256: snapshotDigest(archive),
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
	snapshotWrite(t, build, "main.go", []byte(hostTestBackendSource))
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
		"application.json":     strings.Replace(uploadedManifest, `"id":`, `"backend":{"access":"admin"},"preinstall":"infra/preinstall.sh","id":`, 1),
		"infra/preinstall.sh":  "touch before",
		"infra/install.sh":     "test -e before && printf '%s' \"$APP_BUILD_VERSION\" > after",
		"bin/host":             string(data),
		"bin/container/sample": string(data),
	}
	archive, err := io.ReadAll(zipOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	client := snapshotClient(t, dir, archive, nil)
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
	hostDir := t.TempDir()
	host := backendhost.New(hostDir, catalog, backendhost.Options{GoTool: "/no/go/tool"})
	defer host.Shutdown()
	spec := hostInstance(app.ID, "sample-instance")
	if _, err := host.Ensure(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	script, ok := catalog.Script(app.ID)
	if !ok {
		t.Fatal("missing installer")
	}
	installDir := t.TempDir()
	script = bytes.ReplaceAll(script, []byte("/usr/local/bin/"), []byte(installDir+"/"))
	script = bytes.ReplaceAll(script, []byte(applications.ContainerBuildMarkerDir), []byte(installDir))
	snapshotWrite(t, installDir, "install.sh", script)
	command := exec.CommandContext(t.Context(), "bash", "install.sh")
	command.Dir = installDir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("installer: %v %s", err, output)
	}
	for file, want := range map[string][]byte{
		"sample":             data,
		"after":              []byte(app.Container.BuildVersion),
		"uploaded-app.build": []byte(app.Container.BuildVersion + "\n"),
	} {
		got, err := os.ReadFile(filepath.Join(installDir, file))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("incorrect %s: %v", file, err)
		}
	}
	cleanup, ok := catalog.UninstallScript(app.ID)
	if !ok {
		t.Fatal("missing automatic cleanup")
	}
	cleanup = bytes.ReplaceAll(cleanup, []byte("/usr/local/bin/"), []byte(installDir+"/"))
	cleanup = bytes.ReplaceAll(cleanup, []byte(applications.ContainerBuildMarkerDir), []byte(installDir))
	run := func(name string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "bash", name)
		cmd.Dir = installDir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, output)
		}
	}
	snapshotWrite(t, installDir, "cleanup.sh", cleanup)
	run("cleanup.sh")
	run("cleanup.sh")
	for _, file := range []string{"uploaded-app.commands", "uploaded-app.build", "sample"} {
		if _, err := os.Lstat(filepath.Join(installDir, file)); !os.IsNotExist(err) {
			t.Fatalf("left behind %s: %v", file, err)
		}
	}
	run("install.sh")
	snapshotWrite(t, installDir, "sample", []byte("replacement"))
	run("cleanup.sh")
	if got, err := os.ReadFile(filepath.Join(installDir, "sample")); err != nil || string(got) != "replacement" {
		t.Fatal("removed a replacement command")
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
		ExpectedSHA256: snapshotDigest(broken),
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
	snapshotWrite(t, filepath.Join(hostDir, "bin"), other, []byte("unrelated"))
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
	snapshotWrite(t, filepath.Join(root, applications.PackageApplicationsDir, app.ID, "bin"), "host", []byte("changed"))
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
	snapshotWrite(t, root, "application.json", []byte(uploadedManifest))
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
