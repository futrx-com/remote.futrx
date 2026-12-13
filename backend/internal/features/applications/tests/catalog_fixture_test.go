package tests

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// The catalog these tests load is written here rather than borrowed from the
// applications the server happens to ship. Every capability has a fixture, so
// the loader stays covered even when the shipped catalog changes.
const (
	fixtureService  = "fixture-service"
	fixturePortless = "fixture-portless"
	fixtureUI       = "fixture-ui"
	fixtureBackend  = "fixture-backend"
)

// validBackendMain is the smallest host backend the catalog accepts.
const validBackendMain = `package main

func main() {}
`

// catalogFile wraps contents as a fixture file.
func catalogFile(data string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(data)} }

// fixtureCatalog is a built-in catalog with one application per capability.
func fixtureCatalog() fstest.MapFS {
	file := catalogFile
	return fstest.MapFS{
		"applications/" + fixtureService + "/application.json": file(`{
			"name": "Fixture Service",
			"version": "1.0.0",
			"scopes": ["global", "project"],
			"port": {"internal": 5432, "defaultExternal": 5432},
			"service": {"name": "fixture", "command": ["/usr/local/bin/fixture"]},
			"connection": {"user": "root", "passwordEnv": "FIXTURE_PASSWORD"}
		}`),
		"applications/" + fixtureService + "/infra/install.sh":    file("#!/usr/bin/env bash\necho service\n"),
		"applications/" + fixtureService + "/ui/scripts/main.js":  file("export default () => {}\n"),
		"applications/" + fixtureService + "/ui/style/panel.css":  file(".panel{}\n"),
		"applications/" + fixtureService + "/ui/views/popup.html": file("<p></p>\n"),

		// Portless infrastructure reaches a container without exposing anything
		// and needs a host binary it supplies itself.
		"applications/" + fixturePortless + "/application.json": file(`{
			"name": "Fixture Portless",
			"version": "2.1.0",
			"scopes": ["project"],
			"service": {"name": "fixture-portless", "command": ["/usr/local/bin/fixture-portless"]},
			"hostTools": [{
				"name": "fixture-backup",
				"version": "1.2.3",
				"downloads": {
					"amd64": {
						"url": "https://example.invalid/fixture-backup-amd64",
						"sha256": "0000000000000000000000000000000000000000000000000000000000000000"
					},
					"arm64": {
						"url": "https://example.invalid/fixture-backup-arm64",
						"sha256": "1111111111111111111111111111111111111111111111111111111111111111"
					}
				}
			}]
		}`),
		"applications/" + fixturePortless + "/infra/install.sh": file("#!/usr/bin/env bash\necho portless\n"),

		// A UI application declares its block explicitly rather than relying on the
		// layout convention, so both paths are exercised for real.
		"applications/" + fixtureUI + "/application.json": file(`{
			"name": "Fixture UI",
			"version": "0.4.0",
			"scopes": ["project"],
			"ui": {
				"entry": "scripts/main.js",
				"styles": ["style/panel.css"],
				"views": {"panel": "views/panel.html", "context": "views/context.html"}
			}
		}`),
		"applications/" + fixtureUI + "/ui/scripts/main.js":     file("import './selftest.js'\nexport default () => {}\n"),
		"applications/" + fixtureUI + "/ui/scripts/selftest.js": file("export const ok = true\n"),
		"applications/" + fixtureUI + "/ui/style/panel.css":     file(".panel{}\n"),
		"applications/" + fixtureUI + "/ui/views/panel.html":    file("<p></p>\n"),
		"applications/" + fixtureUI + "/ui/views/context.html":  file("<p></p>\n"),
		"applications/" + fixtureUI + "/ui/assets/logo.svg":     file("<svg/>\n"),

		"applications/" + fixtureBackend + "/application.json": file(`{
			"name": "Fixture Backend",
			"version": "3.0.0",
			"scopes": ["project"],
			"backend": {"access": "registered", "timeoutMs": 10000}
		}`),
		"applications/" + fixtureBackend + "/backend/main.go": file("package main\n\nfunc main() {}\n"),
	}
}

// testRegistry loads the fixture catalog.
func testRegistry(t *testing.T) *service.Catalog {
	t.Helper()
	r, err := service.NewCatalog(fixtureCatalog(), nil)
	if err != nil {
		t.Fatalf("load fixture catalog: %v", err)
	}
	return r
}

// minimalCatalog is a catalog holding applications/example with manifest.
func minimalCatalog(manifest string) fstest.MapFS {
	return fstest.MapFS{
		"applications/example/application.json": {Data: []byte(manifest)},
	}
}

// catalogLoadOne loads catalog as a built-in catalog and returns application
// id with its install script, the way the catalog's loader produced them.
func catalogLoadOne(catalog fstest.MapFS, id string) (service.Application, []byte, error) {
	loaded, err := service.NewCatalog(catalog, nil)
	if err != nil {
		return service.Application{}, nil, err
	}
	application, _ := loaded.Get(id)
	script, _ := loaded.Script(id)
	return application, script, nil
}

// catalogManifest is an application as application.json spells it: the
// service model without the capabilities its MarshalJSON adds for clients.
type catalogManifest service.Application

// catalogValidate loads application as the only entry of a built-in catalog,
// together with every file its manifest names, and returns the load error.
// It is how these tests reach the catalog's validation rules: exactly the way
// a shipped application.json meets them.
func catalogValidate(t *testing.T, application service.Application) error {
	t.Helper()
	_, err := service.NewCatalog(catalogApplicationFiles(t, application), nil)
	return err
}

// catalogApplicationFiles writes application as applications/<id>, with the
// install scripts, UI files, and backend its manifest refers to.
func catalogApplicationFiles(t *testing.T, application service.Application) fstest.MapFS {
	t.Helper()
	id := application.ID
	if id == "" {
		id = "example"
	}
	manifest, err := json.Marshal(catalogManifest(application))
	if err != nil {
		t.Fatal(err)
	}
	root := "applications/" + id + "/"
	files := fstest.MapFS{root + "application.json": {Data: manifest}}
	for _, script := range []string{application.Install, application.Preinstall, application.Uninstall} {
		if script != "" {
			files[root+script] = catalogFile("true\n")
		}
	}
	if application.Backend != nil {
		files[root+"backend/main.go"] = catalogFile(validBackendMain)
	}
	if ui := application.UI; ui != nil {
		files[root+"ui/assets/icon.svg"] = catalogFile("<svg/>\n")
		assets := append([]string{ui.Entry}, ui.Styles...)
		for _, view := range ui.Views {
			assets = append(assets, view)
		}
		for _, asset := range assets {
			if asset != "" {
				files[root+path.Join("ui", asset)] = catalogFile("/* asset */\n")
			}
		}
	}
	return files
}

// catalogPayload decodes the payload a generated install script stages and
// returns its files by archive path.
func catalogPayload(t *testing.T, script []byte) map[string][]byte {
	t.Helper()
	_, encoded, ok := strings.Cut(string(script), "base64 --decode <<'")
	if !ok {
		t.Fatalf("install script stages no payload:\n%s", script)
	}
	marker, encoded, _ := strings.Cut(encoded, "'")
	_, encoded, _ = strings.Cut(encoded, "\n")
	encoded, _, ok = strings.Cut(encoded, "\n"+marker+"\n")
	if !ok {
		t.Fatal("payload is not terminated")
	}
	payload, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(encoded, "\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	return unpackTestPayload(t, payload)
}

// unpackTestPayload reads a gzipped tar payload into memory.
func unpackTestPayload(t *testing.T, payload []byte) map[string][]byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	files := map[string][]byte{}
	archive := tar.NewReader(gz)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		contents, err := io.ReadAll(archive)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = contents
	}
}

// catalogShellQuote renders value as one single-quoted shell word, the way the
// generated scripts quote what they interpolate.
func catalogShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
