package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestArchitecture runs the check on this repository's backend, so this
// module's `go test ./...` fails on any new violation, on a baseline entry
// that is already fixed, or on a guideline quote the README no longer has.
func TestArchitecture(t *testing.T) {
	var out bytes.Buffer
	if code := run(nil, &out, &out); code != 0 {
		t.Fatalf("architecture check failed (exit %d):\n%s", code, out.String())
	}
}

const fixtureModule = "example.com/m"

const goodReadme = "# Thing\n\nOwns things.\n"

// goodModule is a module that follows every rule.
func goodModule(name string) map[string]string {
	dir := "internal/modules/" + name + "/"
	root := "\"" + fixtureModule + "/internal/modules/" + name + "\""
	service := "\"" + fixtureModule + "/internal/modules/" + name + "/service\""
	storage := "\"" + fixtureModule + "/internal/modules/" + name + "/storage\""
	return map[string]string{
		dir + "README.md":    goodReadme,
		dir + "constants.go": "// Package " + name + " holds the module's constants and errors.\npackage " + name + "\n\nconst Route = \"/x\"\n\nconst Limit = 3\n",
		dir + "errors.go":    "package " + name + "\n\nimport \"errors\"\n\nvar ErrMissing = errors.New(\"missing\")\n",
		dir + "service/service.go": "// Package service owns things.\npackage service\n\nimport (\n\t" + root + "\n\t" + storage + "\n)\n\n" +
			"// Service owns things.\ntype Service struct {\n\titems []string\n\tstore *storage.Store\n}\n\n" +
			"// New returns an empty Service.\nfunc New() *Service { return &Service{items: make([]string, 0, " + name + ".Limit)} }\n\n" +
			"// Open returns a Service over its store.\nfunc Open() *Service { return &Service{store: &storage.Store{}} }\n",
		dir + "storage/store.go": "package storage\n\nimport (\n\t\"os\"\n\n\t" + root +
			"\n)\n\n// Store keeps things.\ntype Store struct{}\n\n// Save writes things.\nfunc (s *Store) Save(path string) error {\n\t_ = " + name + ".ErrMissing\n\treturn os.WriteFile(path, nil, 0o600)\n}\n",
		dir + "transport/handler.go": "package transport\n\nimport (\n\t\"net/http\"\n\n\t" + root + "\n\t" + service +
			"\n)\n\n// Handler serves things.\ntype Handler struct{ svc *service.Service }\n\n" +
			"// RegisterRoutes mounts the routes.\nfunc (h *Handler) RegisterRoutes(mux *http.ServeMux) { mux.HandleFunc(" + name + ".Route, h.serve) }\n\n" +
			"// serve answers a request.\nfunc (h *Handler) serve(http.ResponseWriter, *http.Request) {}\n",
		dir + "tests/service_test.go": "package tests\n\nimport (\n\t\"testing\"\n\n\t" + service +
			"\n)\n\nconst want = 3\n\nfunc TestNew(t *testing.T) { _ = service.New(); _ = want }\n",
		"cmd/remote/" + name + ".go": "package main\n\nimport (\n\t_ \"" + fixtureModule + "/internal/modules/" + name +
			"/service\"\n\t_ \"" + fixtureModule + "/internal/modules/" + name + "/transport\"\n)\n",
	}
}

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module " + fixtureModule + "\n\ngo 1.25\n"
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func merge(maps ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func checkModule(t *testing.T, files map[string]string) []Violation {
	t.Helper()
	violations, err := check(writeModule(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return violations
}

// expect fails unless every want (rule, path, detail) is reported.
func expect(t *testing.T, got []Violation, want ...Violation) {
	t.Helper()
	have := map[string]bool{}
	for _, v := range got {
		have[v.key()] = true
	}
	for _, w := range want {
		if !have[w.key()] {
			t.Errorf("missing violation %s %s %q", w.Rule, w.Path, w.Detail)
		}
	}
	if t.Failed() {
		t.Logf("got:\n%s", formatViolations(got))
	}
}

func formatViolations(vs []Violation) string {
	var b strings.Builder
	for _, v := range vs {
		b.WriteString("  " + v.Rule + " " + v.Path + " " + v.Detail + "\n")
	}
	return b.String()
}

func TestCompliantModuleHasNoViolations(t *testing.T) {
	got := checkModule(t, goodModule("thing"))
	if len(got) != 0 {
		t.Fatalf("expected no violations, got:\n%s", formatViolations(got))
	}
}

// New modules are checked automatically. Go files outside the layout are rejected.
func TestModuleDiscovery(t *testing.T) {
	got := checkModule(t, map[string]string{
		"internal/modules/stray.go":            "package modules\n",
		"internal/flat/service/service.go":     "package service\n",
		"internal/stray.go":                    "package internal\n",
		"internal/modules/payments/README.md":  goodReadme,
		"cmd/remote/README.md":                 goodReadme,
		"internal/core/README.md":              goodReadme,
		"internal/integration/hostcli/host.go": "package hostcli\n",
	})
	expect(t, got,
		Violation{Rule: ruleModuleLayout, Path: "internal/stray.go"},
		Violation{Rule: ruleModuleLayout, Path: "internal/modules/stray.go"},
		Violation{Rule: ruleModuleLayout, Path: "internal/flat/service/service.go"},
		Violation{Rule: ruleModuleLayout, Path: "internal/modules/payments", Detail: "missing service/"},
		Violation{Rule: ruleModuleTests, Path: "internal/modules/payments"},
		Violation{Rule: ruleLegacyFreeze, Path: "internal/integration/hostcli/host.go"},
	)
	if len(got) != 6 {
		t.Errorf("unexpected module discovery violations:\n%s", formatViolations(got))
	}
}

func TestImportRules(t *testing.T) {
	const f = "internal/modules/thing/"
	files := merge(goodModule("thing"), goodModule("other"), map[string]string{
		"internal/integration/auth/auth.go":       "package auth\n",
		"internal/integration/filething/store.go": "package filething\n",
		f + "service/io.go":                       "package service\n\nimport (\n\t_ \"net/http\"\n\t_ \"" + fixtureModule + "/internal/modules/thing/storage\"\n)\n",
		f + "transport/peers.go": "package transport\n\nimport (\n\t_ \"" + fixtureModule + "/internal/modules/other/service\"\n\t_ \"" +
			fixtureModule + "/internal/modules/other\"\n\t_ \"" + fixtureModule + "/internal/integration/auth\"\n)\n",
		f + "errors.go": "package thing\n\nimport (\n\t\"errors\"\n\t_ \"net/http\"\n\t_ \"" + fixtureModule +
			"/internal/modules/thing/service\"\n)\n\nvar ErrMissing = errors.New(\"missing\")\n",
		f + "storage/leak.go": "package storage\n\nimport (\n\t_ \"" + fixtureModule + "/internal/modules/thing/transport\"\n\t_ \"" +
			fixtureModule + "/internal/integration/filething\"\n)\n",
		f + "tests/peer_test.go": "package tests\n\nimport _ \"" + fixtureModule + "/internal/modules/other/storage\"\n",
		f + "storage/back.go":    "package storage\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/service\"\n",
	})
	expect(t, checkModule(t, files),
		Violation{Rule: ruleImports, Path: f + "storage/back.go", Detail: "internal/modules/thing/service"},
		Violation{Rule: ruleImports, Path: f + "service/io.go", Detail: "net/http"},
		Violation{Rule: ruleImports, Path: f + "transport/peers.go", Detail: "internal/modules/other/service"},
		Violation{Rule: ruleImports, Path: f + "transport/peers.go", Detail: "internal/modules/other"},
		Violation{Rule: ruleImports, Path: f + "errors.go", Detail: "net/http"},
		Violation{Rule: ruleImports, Path: f + "errors.go", Detail: "internal/modules/thing/service"},
		Violation{Rule: ruleImports, Path: f + "transport/peers.go", Detail: "internal/integration/auth"},
		Violation{Rule: ruleImports, Path: f + "storage/leak.go", Detail: "internal/modules/thing/transport"},
		Violation{Rule: ruleImports, Path: f + "storage/leak.go", Detail: "internal/integration/filething"},
		Violation{Rule: ruleImports, Path: f + "tests/peer_test.go", Detail: "internal/modules/other/storage"},
	)
}

func TestWiringRules(t *testing.T) {
	files := merge(goodModule("thing"), goodModule("other"), map[string]string{
		"internal/integration/billing/billing.go": "package billing\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/storage\"\n",
		// Legacy integrations cannot register module routes.
		"internal/integration/billing/routes.go":        "package billing\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/transport\"\n",
		"internal/integration/transport/routes.go":      "package transport\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/storage\"\n",
		"internal/integration/transport/routes_test.go": "package transport\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/storage\"\n",
		"cmd/remote/thing.go":                           "package main\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/storage\"\n",
		"cmd/rebuild/main.go":                           "package main\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/storage\"\n",
		"cmd/remote/other_extra.go":                     "package main\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/transport\"\n",
		"internal/core/storage/files.go":                "package storage\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/service\"\n",
		"internal/core/storage/names.go":                "package storage\n\nimport _ \"" + fixtureModule + "/internal/modules/thing\"\n",
		"internal/core/helpers/x.go":                    "package helpers\n",
		// Commands are composition roots, and a legacy test may assemble
		// real implementations; legacy code outside the wiring may not.
		"cmd/serve/main.go":                            "package main\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/integration/acme\"\n",
		"internal/integration/filething/store_test.go": "package filething\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/integration/acme\"\n",
		"internal/integration/filething/store.go":      "package filething\n\nimport _ \"" + fixtureModule + "/internal/modules/thing/integration/acme\"\n",
	})
	got := checkModule(t, files)
	expect(t, got,
		Violation{Rule: ruleLegacyFreeze, Path: "internal/integration/billing/billing.go"},
		Violation{Rule: ruleWiring, Path: "internal/integration/billing/billing.go", Detail: "internal/modules/thing/storage"},
		Violation{Rule: ruleLegacyFreeze, Path: "internal/integration/billing/routes.go"},
		Violation{Rule: ruleWiring, Path: "internal/integration/billing/routes.go", Detail: "internal/modules/thing/transport"},
		Violation{Rule: ruleLegacyFreeze, Path: "internal/integration/filething/store.go"},
		Violation{Rule: ruleWiring, Path: "internal/integration/filething/store.go", Detail: "internal/modules/thing/integration/acme"},
		Violation{Rule: ruleWiring, Path: "internal/integration/transport/routes.go", Detail: "internal/modules/thing/storage"},
		Violation{Rule: ruleWiring, Path: "cmd/remote/thing.go", Detail: "internal/modules/thing/storage"},
		Violation{Rule: ruleWiring, Path: "cmd/rebuild/main.go", Detail: "internal/modules/thing/storage"},
		Violation{Rule: ruleRemoteWiring, Path: "cmd/remote/other_extra.go", Detail: "internal/modules/thing/transport"},
		Violation{Rule: ruleImports, Path: "internal/core/storage/files.go", Detail: "internal/modules/thing/service"},
		Violation{Rule: ruleImports, Path: "internal/core/storage/names.go", Detail: "internal/modules/thing"},
		Violation{Rule: ruleCoreLayout, Path: "internal/core/helpers", Detail: "helpers"},
	)
	for _, v := range got {
		if v.Rule == ruleWiring && v.Path == "internal/integration/transport/routes_test.go" {
			t.Errorf("a wiring test may build a module's store: %+v", v)
		}
	}
}

func TestModuleStructureRules(t *testing.T) {
	const f = "internal/modules/thing/"
	files := goodModule("thing")
	delete(files, f+"README.md")
	delete(files, f+"tests/service_test.go")
	files[f+"service/service_test.go"] = "package service\n"
	files[f+"tests/fixture.go"] = "package tests\n"
	files[f+"sub/module.go"] = "package sub\n"
	files[f+"loose.go"] = "package thing\n"
	files[f+"service/Bad_Name.go"] = "package service\n"
	files[f+"service/utils.go"] = "package service\n"
	files[f+"service/ports.go"] = "package service\n"
	files[f+"storage/wrong.go"] = "package store\n"

	expect(t, checkModule(t, files),
		Violation{Rule: ruleModuleReadme, Path: f + "README.md", Detail: "missing"},
		Violation{Rule: ruleModuleTests, Path: "internal/modules/thing"},
		Violation{Rule: ruleTestPlacement, Path: f + "service/service_test.go"},
		Violation{Rule: ruleTestPlacement, Path: f + "tests/fixture.go", Detail: "non-test file"},
		Violation{Rule: ruleModuleLayout, Path: f + "sub"},
		Violation{Rule: ruleFileName, Path: f + "service/Bad_Name.go"},
		Violation{Rule: ruleBannedName, Path: f + "service/utils.go", Detail: "utils.go"},
		Violation{Rule: ruleBannedName, Path: f + "service/ports.go", Detail: "ports.go"},
		Violation{Rule: rulePackageName, Path: f + "storage/wrong.go", Detail: "store"},
	)
}

func TestCodeRules(t *testing.T) {
	const f = "internal/modules/thing/"
	files := merge(goodModule("thing"), map[string]string{
		f + "service/state.go": `package service

import (
	"errors"
	"log"
	"os"
	"regexp"
)

const Max = 1

var ErrLate = errors.New("late")

var cache = map[string]string{}

var pattern = regexp.MustCompile("x")

// Config is the module's settings.
type Config struct{}

// CreatedEvent is published when a thing is created.
type CreatedEvent struct{}

func init() {}

func load() {
	_ = os.Getenv("HOME")
	_, _ = os.ReadFile("x")
	log.Fatal("stop")
	_ = pattern
}
`,
		f + "transport/handler.go": "package transport\n\nimport \"net/http\"\n\nconst other = \"/y\"\n\n// Finder finds things.\ntype Finder interface{ Find() }\n\n" +
			"func extra(mux *http.ServeMux, h http.HandlerFunc) { mux.HandleFunc(other, h) }\n",
		f + "storage/store.go": "package storage\n\nimport \"os\"\n\ntype Store struct{}\n\nfunc (s *Store) Save(path string) error { return os.WriteFile(path, nil, 0o600) }\n",
		f + "constants.go": "package thing\n\nimport \"errors\"\n\nconst Limit = 3\n\nvar ErrInConstants = errors.New(\"x\")\n\n" +
			"type Kind string\n\nfunc Extra() {}\n",
		f + "errors.go": "package thing\n\nimport \"errors\"\n\nvar ErrMissing = errors.New(\"missing\")\n\nconst Code = 1\n\n" +
			"type Wrapped struct{}\n",
	})
	got := checkModule(t, files)
	expect(t, got,
		Violation{Rule: ruleConstPlacement, Path: f + "service/state.go", Detail: "Max"},
		Violation{Rule: ruleErrorPlacement, Path: f + "service/state.go", Detail: "ErrLate"},
		Violation{Rule: ruleConstPlacement, Path: f + "transport/handler.go", Detail: "other"},
		Violation{Rule: ruleErrorPlacement, Path: f + "constants.go", Detail: "ErrInConstants"},
		Violation{Rule: ruleConstPlacement, Path: f + "constants.go", Detail: "Kind"},
		Violation{Rule: ruleConstPlacement, Path: f + "constants.go", Detail: "Extra"},
		Violation{Rule: ruleConstPlacement, Path: f + "errors.go", Detail: "Code"},
		Violation{Rule: ruleErrorPlacement, Path: f + "errors.go", Detail: "Wrapped"},
		Violation{Rule: rulePackageState, Path: f + "service/state.go", Detail: "cache"},
		Violation{Rule: ruleInitFunc, Path: f + "service/state.go", Detail: "init"},
		Violation{Rule: ruleEnvAccess, Path: f + "service/state.go", Detail: "os.Getenv"},
		Violation{Rule: ruleServiceIO, Path: f + "service/state.go", Detail: "os.ReadFile"},
		Violation{Rule: ruleProcessExit, Path: f + "service/state.go", Detail: "log.Fatal"},
	)
	// Config, events, interfaces, and route registration live next to the
	// code that uses them, in any file.
	allowedAnywhere := set("pattern", "Config", "CreatedEvent", "Finder", "HandleFunc")
	for _, v := range got {
		switch {
		case allowedAnywhere[v.Detail]:
			t.Errorf("%s should be allowed in any file: %+v", v.Detail, v)
		case v.Rule == ruleServiceIO && strings.Contains(v.Path, "/storage/"):
			t.Errorf("storage/ may access the disk: %+v", v)
		case v.Rule == ruleConstPlacement && v.Detail == "ErrInConstants", v.Rule == ruleErrorPlacement && v.Detail == "Code":
			t.Errorf("a misplaced declaration is reported once, under its own rule: %+v", v)
		}
	}
}

func TestTypeFileRules(t *testing.T) {
	const f = "internal/modules/thing/"
	files := merge(goodModule("thing"), map[string]string{
		// Service is declared in service/service.go; its methods must be there too.
		f + "service/extra.go": "package service\n\nfunc (s *Service) Extra() {}\n",
		// A topic file may hold several types with methods.
		f + "service/settings.go": "package service\n\ntype Settings struct{}\n\ntype Theme string\n\ntype Mode string\n\n" +
			"func (t Theme) clean() Theme { return t }\n\nfunc (m Mode) clean() Mode { return m }\n",
		f + "storage/cache.go": "package storage\n\ntype Memory struct{}\n\ntype Set[T any] struct{}\n\n" +
			"func (m *Memory) Get() {}\n\nfunc (s *Set[T]) Add(T) {}\n",
		// A method declared away from its generic type.
		f + "storage/set_add.go": "package storage\n\nfunc (s *Set[T]) Remove(T) {}\n",
		// Test fakes may share a file.
		f + "tests/fakes_test.go": "package tests\n\ntype repo struct{}\n\nfunc (repo) Get() {}\n\ntype clock struct{}\n\nfunc (clock) Now() {}\n",
	})
	got := checkModule(t, files)
	expect(t, got,
		Violation{Rule: ruleTypeFile, Path: f + "service/extra.go", Detail: "Service.Extra"},
		Violation{Rule: ruleTypeFile, Path: f + "storage/set_add.go", Detail: "Set.Remove"},
	)
	for _, v := range got {
		if v.Rule == ruleTypeFile && v.Detail != "Service.Extra" && v.Detail != "Set.Remove" {
			t.Errorf("unexpected type-file violation: %+v", v)
		}
	}
}

func TestTypesFirstRules(t *testing.T) {
	const f = "internal/modules/thing/"
	files := merge(goodModule("thing"), map[string]string{
		// Types at the top, then a constructor and methods.
		f + "service/settings.go": "package service\n\ntype Settings struct{}\n\ntype (\n\tTheme string\n\tMode string\n)\n\n" +
			"func DefaultSettings() Settings { return Settings{} }\n\nfunc (t Theme) valid() bool { return t != \"\" }\n",
		// A type declared after a function.
		f + "service/chat.go": "package service\n\ntype Chat struct{}\n\nfunc defaultChat() Chat { return Chat{} }\n\n" +
			"type ChatMode string\n\nfunc (m ChatMode) valid() bool { return m != \"\" }\n",
		// Test files are exempt.
		f + "tests/fakes_test.go": "package tests\n\nfunc helper() {}\n\ntype repo struct{}\n",
	})
	got := checkModule(t, files)
	expect(t, got, Violation{Rule: ruleTypesFirst, Path: f + "service/chat.go", Detail: "ChatMode"})
	for _, v := range got {
		if v.Rule == ruleTypesFirst && v.Detail != "ChatMode" {
			t.Errorf("unexpected types-first violation: %+v", v)
		}
	}
}

func TestDocCommentRules(t *testing.T) {
	const f = "internal/modules/thing/"
	files := merge(goodModule("thing"), map[string]string{
		f + "service/item.go": `package service

// Item is one thing.
type Item struct{}

type Bare struct{}

// Kinds of item.
type (
	// Small is a small item.
	Small int
	Large int
)

//go:generate echo
type OnlyDirective int

// NewItem returns an Item.
func NewItem() Item { return Item{} }

func helper() {}

//
func (i Item) empty() {}

// size reports the item's size.
func (i Item) size() int { return 0 }

func (b *Bare) reset() {}
`,
		// Test files are exempt.
		f + "tests/fakes_test.go": "package tests\n\ntype repo struct{}\n\nfunc (repo) Get() {}\n",
	})
	got := checkModule(t, files)
	want := []string{"Bare", "Large", "OnlyDirective", "helper", "Item.empty", "Bare.reset"}
	for _, detail := range want {
		expect(t, got, Violation{Rule: ruleDocComment, Path: f + "service/item.go", Detail: detail})
	}
	for _, v := range got {
		if v.Rule == ruleDocComment && !slices.Contains(want, v.Detail) {
			t.Errorf("unexpected doc-comment violation: %+v", v)
		}
	}
}

func TestServiceEntryRules(t *testing.T) {
	missingFile := goodModule("thing")
	delete(missingFile, "internal/modules/thing/service/service.go")
	missingFile["internal/modules/thing/service/thing.go"] = "package service\n\ntype Service struct{}\n"

	noNew := merge(goodModule("thing"), map[string]string{
		"internal/modules/thing/service/service.go": "package service\n\ntype Service struct{}\n\nfunc New() int { return 0 }\n",
	})
	noType := merge(goodModule("thing"), map[string]string{
		"internal/modules/thing/service/service.go": "package service\n\ntype Engine struct{}\n\nfunc New() *Engine { return &Engine{} }\n",
	})

	const path = "internal/modules/thing/service/service.go"
	for name, tc := range map[string]struct {
		files  map[string]string
		detail []string
	}{
		"missing file": {missingFile, []string{"missing file"}},
		"no New":       {noNew, []string{"func New"}},
		"no Service":   {noType, []string{"type Service", "func New"}},
		"good":         {goodModule("thing"), nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := checkModule(t, tc.files)
			var details []string
			for _, v := range got {
				if v.Rule == ruleServiceEntry {
					if v.Path != path {
						t.Errorf("violation on %s, want %s", v.Path, path)
					}
					details = append(details, v.Detail)
				}
			}
			slices.Sort(details)
			want := slices.Clone(tc.detail)
			slices.Sort(want)
			if !slices.Equal(details, want) {
				t.Errorf("service-entry details = %q, want %q", details, want)
			}
		})
	}
}

func TestBaselineOnlyShrinks(t *testing.T) {
	files := merge(goodModule("thing"), map[string]string{
		"internal/integration/a/a.go": "package a\n",
		"internal/integration/b/b.go": "package b\n",
	})
	root := writeModule(t, files)
	var out bytes.Buffer

	current, err := check(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveBaseline(filepath.Join(root, baselineFile), current); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"--root", root, "--baseline", filepath.Join(root, baselineFile)}, &out, &out); code != 0 {
		t.Fatalf("check with a matching baseline failed: %s", out.String())
	}

	// A new legacy file is a new violation the baseline does not cover.
	newFile := filepath.Join(root, "internal/integration/c/c.go")
	if err := os.MkdirAll(filepath.Dir(newFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newFile, []byte("package c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"--root", root, "--baseline", filepath.Join(root, baselineFile)}, &out, &out); code != 1 || !strings.Contains(out.String(), "internal/integration/c/c.go") {
		t.Fatalf("new legacy file should fail the check, got:\n%s", out.String())
	}
	out.Reset()
	if code := run([]string{"--root", root, "--baseline", filepath.Join(root, baselineFile), "--prune"}, &out, &out); code != 1 {
		t.Fatalf("--prune must not accept new violations, got:\n%s", out.String())
	}
	if err := os.Remove(newFile); err != nil {
		t.Fatal(err)
	}

	// Moving a legacy file out leaves a stale entry until --prune removes it.
	if err := os.Remove(filepath.Join(root, "internal/integration/a/a.go")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"--root", root, "--baseline", filepath.Join(root, baselineFile)}, &out, &out); code != 1 || !strings.Contains(out.String(), "--prune") {
		t.Fatalf("a fixed entry should ask for --prune, got:\n%s", out.String())
	}
	out.Reset()
	if code := run([]string{"--root", root, "--baseline", filepath.Join(root, baselineFile), "--prune"}, &out, &out); code != 0 {
		t.Fatalf("--prune failed: %s", out.String())
	}
	entries, _, err := loadBaseline(filepath.Join(root, baselineFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Path != "internal/integration/b/b.go" {
		t.Fatalf("baseline after prune = %+v, want only internal/integration/b/b.go", entries)
	}
}

func TestServiceLayerRules(t *testing.T) {
	const f = "internal/modules/thing/"
	thing := fixtureModule + "/internal/modules/thing"
	files := merge(goodModule("thing"), goodModule("other"), map[string]string{
		"internal/modules/bare/README.md":          goodReadme,
		"internal/modules/bare/tests/bare_test.go": "package tests\n",
		f + "transport/renamed.go":                 "package transport\n\nimport svc \"" + thing + "/service\"\n\nvar _ = svc.New\n",
		f + "transport/root.go":                    "package transport\n\nimport th \"" + thing + "\"\n\nvar _ = th.Limit\n",
		"internal/modules/other/service/peer.go": "package service\n\nimport (\n\t\"" + thing + "\"\n\t\"" + thing +
			"/service\"\n)\n\nvar _ = thing.ErrMissing\n\nvar _ = service.New\n",
		"internal/integration/legacy/legacy.go": "package legacy\n\nimport serviceThing \"" + thing + "/service\"\n\nvar _ = serviceThing.New\n",
	})
	got := checkModule(t, files)
	expect(t, got,
		Violation{Rule: ruleModuleLayout, Path: "internal/modules/bare", Detail: "missing service/"},
		Violation{Rule: ruleImportName, Path: f + "transport/renamed.go", Detail: "internal/modules/thing/service"},
		Violation{Rule: ruleImportName, Path: f + "transport/root.go", Detail: "internal/modules/thing"},
		Violation{Rule: ruleImportName, Path: "internal/modules/other/service/peer.go", Detail: "internal/modules/thing/service"},
	)
	for _, v := range got {
		switch {
		case v.Rule == ruleImportName && strings.HasPrefix(v.Path, "internal/integration/"):
			t.Errorf("legacy folders keep their own import names: %+v", v)
		case v.Rule == ruleImportName && v.Detail == "internal/modules/thing" && strings.HasSuffix(v.Path, "peer.go"):
			t.Errorf("a module's root imported under its own name is fine: %+v", v)
		case v.Rule == ruleImports && strings.HasSuffix(v.Path, "peer.go"):
			t.Errorf("a service may use another module's constants, errors, and service: %+v", v)
		}
	}
}

// A module may split service/ into subpackages. Each keeps its own constants
// and errors, is imported under its folder name inside the module and as
// <module><folder> outside it, and declares Service and New only where it
// has a service.go. Its tests live in tests/ like any module's: one beside
// the code is reported.
func TestSplitServiceRules(t *testing.T) {
	const h = "internal/modules/harness/"
	harness := fixtureModule + "/internal/modules/harness"
	files := merge(goodModule("thing"), goodModule("other"), map[string]string{
		"internal/integration/filething/store.go": "package filething\n",
		h + "README.md":                 goodReadme,
		h + "service/registry.go":       "package service\n\n// Registry lists providers.\ntype Registry struct{}\n",
		h + "service/constants.go":      "package service\n\nconst Limit = 3\n",
		h + "service/errors.go":         "package service\n\nimport \"errors\"\n\nvar ErrMissing = errors.New(\"missing\")\n",
		h + "service/auth/constants.go": "package auth\n\nconst Timeout = 1\n",
		h + "service/auth/vault.go": "package auth\n\nimport \"" + harness + "/service\"\n\n" +
			"const Retries = 2\n\n// Vault keeps accounts.\ntype Vault struct{ registry *service.Registry }\n",
		h + "service/auth/service.go":     "package auth\n\n// Engine signs in.\ntype Engine struct{}\n",
		h + "service/auth/vault_test.go":  "package auth\n\nimport _ \"" + fixtureModule + "/internal/integration/filething\"\n",
		h + "tests/auth_test.go":          "package tests\n",
		h + "service/auth/deep/nested.go": "package deep\n",
		h + "service/quota/service.go": "package quota\n\n// Service keeps readings.\ntype Service struct{}\n\n" +
			"// New returns a Service.\nfunc New() *Service { return &Service{} }\n",
		h + "service/quota/renamed.go":                "package quota\n\nimport harnessauth \"" + harness + "/service/auth\"\n\nvar _ harnessauth.Vault\n",
		h + "service/quota/sibling.go":                "package quota\n\nimport \"" + harness + "/service/auth\"\n\nvar _ auth.Vault\n",
		"internal/modules/other/service/wrong.go":     "package service\n\nimport \"" + harness + "/service/auth\"\n\nvar _ auth.Vault\n",
		"internal/modules/other/service/right.go":     "package service\n\nimport harnessauth \"" + harness + "/service/auth\"\n\nvar _ harnessauth.Vault\n",
		"internal/modules/thing/service/constants.go": "package service\n\nconst Extra = 1\n",
	})
	got := checkModule(t, files)
	expect(t, got,
		Violation{Rule: ruleConstPlacement, Path: h + "service/auth/vault.go", Detail: "Retries"},
		Violation{Rule: ruleServiceEntry, Path: h + "service/auth/service.go", Detail: "type Service"},
		Violation{Rule: ruleServiceEntry, Path: h + "service/auth/service.go", Detail: "func New"},
		Violation{Rule: ruleImports, Path: h + "service/auth/vault_test.go", Detail: "internal/integration/filething"},
		Violation{Rule: ruleTestPlacement, Path: h + "service/auth/vault_test.go"},
		Violation{Rule: ruleModuleLayout, Path: h + "service/auth/deep"},
		Violation{Rule: ruleImportName, Path: h + "service/quota/renamed.go", Detail: "internal/modules/harness/service/auth"},
		Violation{Rule: ruleImportName, Path: "internal/modules/other/service/wrong.go", Detail: "internal/modules/harness/service/auth"},
		Violation{Rule: ruleConstPlacement, Path: "internal/modules/thing/service/constants.go", Detail: "Extra"},
	)
	for _, v := range got {
		switch {
		case v.Rule == ruleModuleTests && v.Path == "internal/modules/harness":
			t.Errorf("the module's tests/ holds a test: %+v", v)
		case v.Rule == ruleServiceEntry && v.Path == h+"service/service.go":
			t.Errorf("a split service/ needs no root service.go: %+v", v)
		case v.Rule == ruleServiceEntry && strings.HasPrefix(v.Path, h+"service/quota/"):
			t.Errorf("quota declares Service and New: %+v", v)
		case (v.Rule == ruleConstPlacement || v.Rule == ruleErrorPlacement) && strings.HasSuffix(v.Path, "s.go") &&
			strings.HasPrefix(v.Path, h) && !strings.HasSuffix(v.Path, "vault.go"):
			t.Errorf("a split service keeps constants and errors per package: %+v", v)
		case v.Rule == ruleImports && strings.HasPrefix(v.Path, h+"service/") && !strings.HasSuffix(v.Path, "_test.go"):
			t.Errorf("service packages may import each other: %+v", v)
		case v.Rule == ruleImportName && (strings.HasSuffix(v.Path, "vault.go") || strings.HasSuffix(v.Path, "sibling.go") || strings.HasSuffix(v.Path, "right.go")):
			t.Errorf("import named as the rule wants: %+v", v)
		}
	}
}

// An integration package may build on another integration package of its own
// module, such as a shared CLI runtime, but never on another module's.
func TestIntegrationSharesWithinItsModule(t *testing.T) {
	const f = "internal/modules/thing/"
	thing := fixtureModule + "/internal/modules/thing"
	files := merge(goodModule("thing"), goodModule("other"), map[string]string{
		f + "integration/runtime/process.go": "package runtime\n\n// Process runs a command.\ntype Process struct{}\n",
		f + "integration/cli/cli.go": "package cli\n\nimport \"" + thing + "/integration/runtime\"\n\n" +
			"// CLI wraps a process.\ntype CLI struct{ process runtime.Process }\n",
		"internal/modules/other/integration/peer/peer.go": "package peer\n\nimport _ \"" + thing + "/integration/runtime\"\n",
	})
	got := checkModule(t, files)
	expect(t, got, Violation{Rule: ruleImports, Path: "internal/modules/other/integration/peer/peer.go", Detail: "internal/modules/thing/integration/runtime"})
	for _, v := range got {
		if v.Rule == ruleImports && v.Path == f+"integration/cli/cli.go" {
			t.Errorf("an integration may import its own module's integration packages: %+v", v)
		}
	}
}

// core/version is a core area, and a module's service/ may import it like
// core/access, core/audit, and core/events. The widening is for service/
// only: storage/ still reaches core through core/storage alone.
func TestCoreVersionIsSharedWithServices(t *testing.T) {
	const f = "internal/modules/thing/"
	coreVersion := "\"" + fixtureModule + "/internal/core/version\""
	files := merge(goodModule("thing"), map[string]string{
		"internal/core/version/release.go": "// Package version orders release tags.\npackage version\n\n" +
			"// Release is a parsed release tag.\ntype Release []int\n",
		f + "service/release.go": "package service\n\nimport coreversion " + coreVersion + "\n\n" +
			"// Latest is the newest release this service knows.\nvar Latest coreversion.Release\n",
		f + "storage/release.go": "package storage\n\nimport coreversion " + coreVersion + "\n\n" +
			"// Stored is the release the store last wrote.\nvar Stored coreversion.Release\n",
	})
	got := checkModule(t, files)
	for _, v := range got {
		if v.Rule == ruleCoreLayout {
			t.Errorf("core/version is a core area, got %+v", v)
		}
		if v.Path == f+"service/release.go" && v.Rule == ruleImports {
			t.Errorf("service/ may import core/version, got %+v", v)
		}
	}
	found := false
	for _, v := range got {
		if v.Rule == ruleImports && v.Path == f+"storage/release.go" && v.Detail == "internal/core/version" {
			found = true
		}
	}
	if !found {
		t.Errorf("storage/ importing core/version was not reported: %+v", got)
	}
}

func TestRemoteTestsMayWireSeveralModules(t *testing.T) {
	importOne := func(path string) string {
		return "package main\n\nimport _ \"" + fixtureModule + path + "\"\n"
	}
	files := merge(goodModule("thing"), goodModule("other"), map[string]string{
		"cmd/remote/thing.go":        importOne("/internal/modules/thing/transport"),
		"cmd/remote/other_wiring.go": importOne("/internal/modules/thing/storage"),
		"cmd/remote/routes_test.go": "package main\n\nimport (\n\t_ \"" + fixtureModule + "/internal/modules/thing/transport\"\n\t_ \"" +
			fixtureModule + "/internal/modules/other/storage\"\n)\n",
	})
	expect(t, checkModule(t, files),
		Violation{Rule: ruleRemoteWiring, Path: "cmd/remote/other_wiring.go", Detail: "internal/modules/thing/storage"},
	)
}

func TestCatalogHelperImports(t *testing.T) {
	const helper = "pkg/harnesstest/catalog.go"
	got := checkModule(t, map[string]string{
		helper: "package harnesstest\nimport (\n_ \"" + fixtureModule + "/internal/modules/harness/integration/builtin\"\n_ \"" + fixtureModule + "/internal/modules/harness/integration/process\"\n)\n",
	})
	expect(t, got, Violation{Rule: ruleWiring, Path: helper, Detail: "internal/modules/harness/integration/process"})
	if len(got) != 1 {
		t.Errorf("unexpected catalog helper violations:\n%s", formatViolations(got))
	}
}

func TestServerCompositionBoundary(t *testing.T) {
	const command = `package main
import (
 "log"
 "os"
)

// run reads configuration and terminates the process.
func run() { log.Fatal(os.Getenv("X")) }
`
	got := checkModule(t, map[string]string{
		"cmd/remote/main.go":     command,
		"cmd/remote/http.go":     command,
		"cmd/remote/other.go":    "package remote\n",
		"internal/app/wiring.go": "package app\n",
	})
	expect(t, got,
		Violation{Rule: ruleEnvAccess, Path: "cmd/remote/http.go", Detail: "os.Getenv"},
		Violation{Rule: ruleProcessExit, Path: "cmd/remote/http.go", Detail: "log.Fatal"},
		Violation{Rule: rulePackageName, Path: "cmd/remote/other.go", Detail: "remote"},
		Violation{Rule: ruleModuleLayout, Path: "internal/app/wiring.go"},
	)
	if len(got) != 4 {
		t.Errorf("unexpected server wiring violations:\n%s", formatViolations(got))
	}
}
