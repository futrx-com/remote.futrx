package tests

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// catalogLoadError loads files as applications/example of a built-in catalog
// with a minimal project manifest, unless files carries its own, and returns
// the load error.
func catalogLoadError(t *testing.T, files map[string]*fstest.MapFile) error {
	t.Helper()
	catalog := minimalCatalog(`{"name": "Example", "version": "1", "scopes": ["project"]}`)
	for name, file := range files {
		catalog["applications/example/"+name] = file
	}
	_, _, err := catalogLoadOne(catalog, "example")
	return err
}

// The root of the host backend tree hides backend/container/ from every way
// of listing it: whole, in batches, and by name.
func TestBackendSourceRootHidesTheContainerFromEveryListing(t *testing.T) {
	registry, err := service.NewCatalog(backendTree(map[string]string{
		"applications/split/application.json":            `{ "name": "Split", "version": "1", "scopes": ["global"] }`,
		"applications/split/backend/main.go":             validBackendMain,
		"applications/split/backend/api/api.go":          "package api\n",
		"applications/split/backend/lifecycle/events.go": "package lifecycle\n",
		"applications/split/backend/container/main.go":   validBackendMain,
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	source, ok := registry.BackendSource("split")
	if !ok {
		t.Fatal("no host backend source")
	}
	want := []string{"api", "lifecycle", "main.go"}
	names := func(entries []fs.DirEntry) []string {
		out := make([]string, 0, len(entries))
		for _, entry := range entries {
			out = append(out, entry.Name())
		}
		sort.Strings(out)
		return out
	}
	openRoot := func() fs.ReadDirFile {
		t.Helper()
		file, err := source.Open(".")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		directory, ok := file.(fs.ReadDirFile)
		if !ok {
			t.Fatal("the backend root is not a directory")
		}
		return directory
	}

	whole, err := openRoot().ReadDir(-1)
	if err != nil || strings.Join(names(whole), ",") != strings.Join(want, ",") {
		t.Fatalf("ReadDir(-1) = %v, %v; want %v", names(whole), err, want)
	}
	for _, batch := range []int{1, 2, 3} {
		directory := openRoot()
		var listed []fs.DirEntry
		for {
			entries, err := directory.ReadDir(batch)
			if len(entries) > batch {
				t.Fatalf("ReadDir(%d) returned %d entries", batch, len(entries))
			}
			listed = append(listed, entries...)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if got := names(listed); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("ReadDir(%d) batches = %v, want %v", batch, got, want)
		}
	}
	if _, err := fs.ReadDir(source, "container"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadDir(container) = %v, want not found", err)
	}
	if entries, err := fs.ReadDir(source, "api"); err != nil || len(entries) != 1 {
		t.Errorf("ReadDir(api) = %v, %v", entries, err)
	}
	if _, err := fs.ReadFile(source, "main.go"); err != nil {
		t.Errorf("read main.go: %v", err)
	}
}

// A backend/ that holds no host source, or is not a directory, is no backend;
// declaring one there is an error. Test files at the root of a legacy api/
// layout still compete with its executable.
func TestBackendWithoutHostSourceAndStrayLegacyRootFiles(t *testing.T) {
	icon := catalogFile("<svg/>\n")
	if err := catalogLoadError(t, map[string]*fstest.MapFile{
		"backend":            catalogFile("not a directory\n"),
		"ui/assets/icon.svg": icon,
	}); err != nil {
		t.Errorf("a backend file that is not a directory failed the load: %v", err)
	}
	err := catalogLoadError(t, map[string]*fstest.MapFile{
		"application.json":          catalogFile(`{"name": "Example", "version": "1", "scopes": ["project"], "backend": {}}`),
		"backend/container/main.go": catalogFile(validBackendMain),
	})
	if err == nil || !strings.Contains(err.Error(), "declares backend but applications/example/backend has no host source") {
		t.Errorf("declared container-only backend = %v", err)
	}
	err = catalogLoadError(t, map[string]*fstest.MapFile{
		"backend/api/main.go":  catalogFile(validBackendMain),
		"backend/main_test.go": catalogFile("package main\n"),
	})
	if err == nil || !strings.Contains(err.Error(), "conflicts with legacy executable applications/example/backend/api") {
		t.Errorf("stray root test file = %v", err)
	}
}

// Container source holds what a Go build would read: hidden and underscore
// directories and hidden files are left out, a directory left with nothing is
// an error, and a cmd/ file that is not in a command directory names no
// command.
func TestContainerSourceSkipsWhatGoIgnores(t *testing.T) {
	err := catalogLoadError(t, map[string]*fstest.MapFile{
		"backend/container/.keep":        catalogFile(""),
		"backend/container/.git/config":  catalogFile("[core]\n"),
		"backend/container/_old/main.go": catalogFile(validBackendMain),
	})
	if err == nil || !strings.Contains(err.Error(), "backend/container exists but carries no source") {
		t.Fatalf("hidden-only container source = %v", err)
	}

	catalog := minimalCatalog(`{"name": "Example", "version": "1", "scopes": ["project"]}`)
	for name, contents := range map[string]string{
		"backend/container/cmd/agent/main.go": validBackendMain,
		"backend/container/cmd/agent/util.go": "package main\n",
		"backend/container/cmd/doc.go":        "package cmd\n",
		"backend/container/.hidden/x.go":      "package x\n",
		"backend/container/_vendor/y.go":      "package y\n",
		"backend/container/internal/.env":     "SECRET=1\n",
		"backend/container/internal/z/z.go":   "package z\n",
	} {
		catalog["applications/example/"+name] = catalogFile(contents)
	}
	application, script, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(application.Container.Commands, ",") != "agent" {
		t.Errorf("commands = %v, want only agent", application.Container.Commands)
	}
	packed := catalogPayload(t, script)
	for _, name := range []string{"infra/cmd/agent/main.go", "infra/cmd/doc.go", "infra/internal/z/z.go"} {
		if _, ok := packed[name]; !ok {
			t.Errorf("payload is missing %s", name)
		}
	}
	for _, name := range []string{"infra/.hidden/x.go", "infra/_vendor/y.go", "infra/internal/.env"} {
		if _, ok := packed[name]; ok {
			t.Errorf("payload carries %s", name)
		}
	}
}

// Container source is bounded twice: by what it holds and by what it packs to.
func TestContainerSourceSizeLimits(t *testing.T) {
	if testing.Short() {
		t.Skip("packs tens of megabytes")
	}
	err := catalogLoadError(t, map[string]*fstest.MapFile{
		"backend/container/main.go":  catalogFile(validBackendMain),
		"backend/container/data.bin": {Data: make([]byte, 33<<20)},
	})
	if err == nil || !strings.Contains(err.Error(), "exceeds 32 MiB of source") {
		t.Errorf("oversized source = %v", err)
	}
	random := make([]byte, 9<<20)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	err = catalogLoadError(t, map[string]*fstest.MapFile{
		"backend/container/main.go":  catalogFile(validBackendMain),
		"backend/container/data.bin": {Data: random},
	})
	if err == nil || !strings.Contains(err.Error(), "exceeds 8 MiB packed") {
		t.Errorf("oversized packed source = %v", err)
	}
}

// infraPayloadOf gzips raw, which need not be a tar archive.
func infraPayloadOf(t *testing.T, raw []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	compressed := gzip.NewWriter(&out)
	if _, err := compressed.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// An infra payload is refused before it reaches a container when it is too
// big as shipped or once expanded, is not gzip, is not a tar archive, or names
// a path twice.
func TestInfraPayloadRejectsOversizedAndMalformedArchives(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload []byte
		want    string
	}{
		{"too big as shipped", make([]byte, 8<<20+1), "infra payload exceeds 8 MiB"},
		{"not gzip", []byte("plain text"), "infra payload: gzip"},
		{"not a tar archive", infraPayloadOf(t, bytes.Repeat([]byte("x"), 1024)), "infra payload:"},
		{"too big expanded", infraPayloadOf(t, make([]byte, 33<<20)), "exceeds 32 MiB expanded"},
		{"a path twice", infraPayloadTwice(t), `duplicate infra payload path "infra/go.mod"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := catalogLoadOne(payloadCatalog(tc.payload, []byte("true\n")), "example")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("load = %v, want %q", err, tc.want)
			}
		})
	}
}

// infraPayloadTwice is a payload naming infra/go.mod twice.
func infraPayloadTwice(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	compressed := gzip.NewWriter(&out)
	archive := tar.NewWriter(compressed)
	for range 2 {
		if err := archive.WriteHeader(&tar.Header{Name: "infra/go.mod", Typeflag: tar.TypeReg, Mode: 0o644, Size: 3}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte("go\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A manifest that is missing, truncated, mistyped, or followed by more JSON
// fails the load and says why; a stored package's manifest that is not JSON
// at all is listed with its reason instead.
func TestManifestDecodingFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{"truncated object", `{"name": "Example"`, "parse application.json"},
		{"truncated array", `{"scopes": ["project"`, "parse application.json"},
		{"misplaced delimiter", `{"name": ]}`, "parse application.json"},
		{"mistyped field", `{"name": 5}`, "parse application.json: json: cannot unmarshal number"},
		{"trailing garbage", `{} x`, "parse application.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := catalogDecode([]byte(tc.raw))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("decode = %v, want %q", err, tc.want)
			}
		})
	}
	_, err := service.NewCatalog(fstest.MapFS{"applications/example/ui/assets/icon.svg": catalogFile("<svg/>")}, nil)
	if err == nil || !strings.Contains(err.Error(), "read application.json") {
		t.Fatalf("missing manifest = %v", err)
	}

	catalog := catalogPersisted(t, map[string]string{"broken/application.json": "{"})
	packages := catalog.Packages()
	if len(packages) != 1 || !strings.Contains(packages[0].Error, "parse application.json") {
		t.Fatalf("stored package with a broken manifest = %+v", packages)
	}
}

// skills/ must be a directory of skill directories; loose files in it are
// ignored, and a skills/ holding none ships no skills.
func TestSkillsDirectoryShape(t *testing.T) {
	if _, err := skillCatalog(map[string]string{"applications/kit/skills": "not a directory\n"}); err == nil ||
		!strings.Contains(err.Error(), "skills:") {
		t.Fatalf("skills file = %v, want a skills error", err)
	}
	r, err := skillCatalog(map[string]string{
		"applications/kit/skills/README.md":        "# notes\n",
		"applications/kit/skills/inspect/SKILL.md": "# inspect\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if application, _ := r.Get("kit"); strings.Join(application.Skills, ",") != "inspect" {
		t.Errorf("skills = %v, want only the skill directory", application.Skills)
	}
	r, err = skillCatalog(map[string]string{"applications/kit/skills/README.md": "# notes\n"})
	if err != nil {
		t.Fatal(err)
	}
	if application, _ := r.Get("kit"); application.Skills != nil {
		t.Errorf("skills = %v, want none", application.Skills)
	}
	if _, ok := r.Skill("unknown", "inspect"); ok {
		t.Error("read a skill of an unknown application")
	}
}

// A catalog filesystem without an applications/ directory is not a catalog.
func TestCatalogWithoutApplicationsDirectoryFailsToLoad(t *testing.T) {
	if _, err := service.NewCatalog(fstest.MapFS{"README.md": catalogFile("# nothing\n")}, nil); err == nil ||
		!strings.Contains(err.Error(), "read application catalog") {
		t.Fatalf("load = %v, want the missing catalog directory reported", err)
	}
}
