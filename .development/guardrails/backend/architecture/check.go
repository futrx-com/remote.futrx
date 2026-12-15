package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const modulesDir = "internal/modules"

// Violation is one broken rule. Rule, Path, and Detail identify it in the
// baseline, so none of them may contain line numbers. Line is where it is,
// for reports and pull request comments only; 0 when it concerns a whole
// file or folder.
type Violation struct {
	Rule    string `json:"rule"`
	Path    string `json:"path"`
	Detail  string `json:"detail,omitempty"`
	Message string `json:"-"`
	Line    int    `json:"-"`
}

func (v Violation) key() string { return v.Rule + "\x00" + v.Path + "\x00" + v.Detail }

type zone int

const (
	zoneOther     zone = iota // cmd/, pkg/, and the module root
	zoneMisplaced             // Go files outside the allowed internal/ directories
	zoneLegacy                // internal/integration/ only
	zoneModule                // internal/modules/<name>/...
	zoneCore                  // internal/core/<area>/...
	zoneRemote                // cmd/remote/
)

const (
	layerRoot        = "root" // the module folder itself: constants.go, errors.go, and its data types
	layerService     = "service"
	layerStorage     = "storage"
	layerTransport   = "transport"
	layerIntegration = "integration"
	layerInternal    = "internal"
	layerTests       = "tests"
	layerUnknown     = "unknown"
)

type location struct {
	zone   zone
	dir    string
	module string // zoneModule: the module folder
	layer  string // zoneModule: one of the layer constants
	sub    string // zoneModule: the service/ subpackage folder, or empty
	area   string // zoneCore: the core area
}

func locate(dir string) location {
	loc := location{dir: dir}
	if dir == "cmd/remote" {
		loc.zone = zoneRemote
		return loc
	}
	parts := strings.Split(dir, "/")
	if parts[0] != "internal" {
		return loc
	}
	loc.zone = zoneMisplaced
	if len(parts) < 2 {
		return loc
	}
	switch parts[1] {
	case "core":
		loc.zone = zoneCore
		if len(parts) > 2 {
			loc.area = parts[2]
		}
	case "integration":
		loc.zone = zoneLegacy
	case "modules":
		if len(parts) < 3 {
			return loc
		}
		loc.zone = zoneModule
		loc.module = parts[2]
		loc.layer = moduleLayer(parts[3:])
		if loc.layer == layerService && len(parts) == 5 {
			loc.sub = parts[4]
		}
	}
	return loc
}

func moduleLayer(rest []string) string {
	switch {
	case len(rest) == 0:
		return layerRoot
	case len(rest) == 1 && (rest[0] == layerService || rest[0] == layerStorage || rest[0] == layerTransport || rest[0] == layerTests):
		return rest[0]
	case rest[0] == layerService && len(rest) == 2:
		return layerService
	case rest[0] == layerIntegration && len(rest) == 2:
		return layerIntegration
	case rest[0] == layerInternal:
		return layerInternal
	}
	return layerUnknown
}

type sourceFile struct {
	path string // slash path relative to the module root
	name string
	test bool
	loc  location
	ast  *ast.File
}

type checker struct {
	root       string
	goModule   string
	fset       *token.FileSet
	files      []*sourceFile
	paths      map[string]bool // every file, relative to the root
	goDirs     map[string]bool // every directory holding Go files
	modules    map[string]bool // folder names under internal/modules
	split      map[string]bool // modules whose service/ has subpackages
	violations map[string]Violation

	typeFiles map[string]string // "dir.Type" -> file declaring the type
	methods   []method          // checked against typeFiles once every file is read
}

// method is a method declaration in a file that type-file checks.
type method struct {
	dir, file, recv, name string
	pos                   token.Pos
}

// check returns every violation in the backend module at root, sorted.
func check(root string) ([]Violation, error) {
	module, err := modulePath(root)
	if err != nil {
		return nil, err
	}
	c := &checker{
		root:       root,
		goModule:   module,
		fset:       token.NewFileSet(),
		paths:      map[string]bool{},
		goDirs:     map[string]bool{},
		modules:    map[string]bool{},
		split:      map[string]bool{},
		violations: map[string]Violation{},
		typeFiles:  map[string]string{},
	}
	if err := c.load(); err != nil {
		return nil, err
	}
	for dir := range c.goDirs {
		if loc := locate(dir); loc.zone == zoneModule && loc.sub != "" {
			c.split[loc.module] = true
		}
	}
	for _, f := range c.files {
		c.checkFile(f)
	}
	c.checkModules()
	c.checkDirs()
	c.checkTypeFiles()

	out := make([]Violation, 0, len(c.violations))
	for _, v := range c.violations {
		out = append(out, v)
	}
	sortViolations(out)
	return out, nil
}

func modulePath(root string) (string, error) {
	file, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("read go.mod (pass --root with the backend folder): %w", err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "module "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", fmt.Errorf("go.mod has no module line")
}

func (c *checker) load() error {
	return filepath.WalkDir(c.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(c.root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			name := d.Name()
			if rel == "public" || name == "testdata" || name == "node_modules" || name == "vendor" ||
				strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			if path.Dir(rel) == modulesDir {
				c.modules[name] = true
			}
			return nil
		}
		c.paths[rel] = true
		if !strings.HasSuffix(rel, ".go") {
			return nil
		}
		parsed, err := parser.ParseFile(c.fset, p, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		dir := path.Dir(rel)
		c.goDirs[dir] = true
		c.files = append(c.files, &sourceFile{
			path: rel,
			name: path.Base(rel),
			test: strings.HasSuffix(rel, "_test.go"),
			loc:  locate(dir),
			ast:  parsed,
		})
		return nil
	})
}

func (c *checker) add(ruleID, filePath, detail, message string) {
	c.addAt(token.NoPos, ruleID, filePath, detail, message)
}

// addAt records a violation at pos, the code it concerns.
func (c *checker) addAt(pos token.Pos, ruleID, filePath, detail, message string) {
	v := Violation{Rule: ruleID, Path: filePath, Detail: detail, Message: message}
	if pos.IsValid() {
		v.Line = c.fset.Position(pos).Line
	}
	if _, seen := c.violations[v.key()]; !seen {
		c.violations[v.key()] = v
	}
}

func (c *checker) checkFile(f *sourceFile) {
	c.checkImports(f)
	switch f.loc.zone {
	case zoneMisplaced:
		c.add(ruleModuleLayout, f.path, "", "Place module code under internal/modules/<name>/.")
	case zoneLegacy:
		if !f.test {
			c.add(ruleLegacyFreeze, f.path, "", "")
		}
	case zoneModule, zoneCore, zoneRemote:
		c.checkNames(f)
		if f.loc.zone == zoneModule {
			c.checkTestPlacement(f)
		}
		if !f.test {
			c.checkCalls(f)
			c.checkDecls(f)
		}
	}
}

// --- imports -------------------------------------------------------------

const (
	classStd               = "std"
	classExternal          = "external"
	classShared            = "shared"
	classOtherRoot         = "other-root"
	classOtherService      = "other-service"
	classOtherSub          = "other-sub"
	classRemote            = "remote"
	classLegacyIntegration = "legacy-integration"
)

// classify names what an import is from the importing file's point of view.
// Module-relative classes are "self-<layer>", "other-service", or "other-sub".
func (c *checker) classify(src location, importPath string) (class, target string) {
	if importPath != c.goModule && !strings.HasPrefix(importPath, c.goModule+"/") {
		if strings.Contains(strings.SplitN(importPath, "/", 2)[0], ".") {
			return classExternal, importPath
		}
		return classStd, importPath
	}
	target = strings.TrimPrefix(strings.TrimPrefix(importPath, c.goModule), "/")
	t := locate(target)
	switch t.zone {
	case zoneModule:
		if src.zone == zoneModule && t.module == src.module {
			return "self-" + t.layer, target
		}
		switch t.layer {
		case layerRoot:
			return classOtherRoot, target
		case layerService:
			return classOtherService, target
		}
		return classOtherSub, target
	case zoneCore:
		return "core:" + t.area, target
	case zoneRemote:
		return classRemote, target
	case zoneLegacy:
		return classLegacyIntegration, target
	}
	return classShared, target
}

// allowedImports lists what each module layer may import, besides the
// standard library and third-party modules (see forbiddenPackages).
// "core:*" allows every core area.
var allowedImports = map[string]map[string]bool{
	layerRoot:        set(classOtherRoot, classShared),
	layerService:     set("self-root", "self-service", "self-storage", "self-internal", classOtherRoot, classOtherService, "core:access", "core:audit", "core:events", "core:output", "core:version", classShared),
	layerStorage:     set("self-root", "self-internal", "core:storage", classShared),
	layerTransport:   set("self-root", "self-service", "self-internal", "core:transport", classShared),
	layerIntegration: set("self-root", "self-service", "self-integration", "self-internal", "core:*", classLegacyIntegration, classShared),
	layerInternal:    set("self-root", "self-service", "core:*", classShared),
}

var importRules = map[string]string{
	layerRoot:        "the module folder (constants, errors, and data types) may import only other modules' roots and shared packages",
	layerService:     "service/ may import its module's root, storage/, and other service/ packages, other modules' roots and service/, core/access, core/audit, core/events, core/output, core/version, and shared packages",
	layerStorage:     "storage/ may import only its own module's root (constants, errors, and data types), core/storage, and shared packages",
	layerTransport:   "transport/ may import only its own module's constants, errors, and service/, core/transport, and shared packages",
	layerIntegration: "integration/<system>/ may import only its own module's constants, errors, service/, and other integration/ packages, core, and shared packages",
	layerInternal:    "internal/ may import only its own module's constants, errors, and service/, core, and shared packages",
	layerTests:       "tests/ may not import another module's storage, transport, or integration",
}

// testsForbidden is what a module's tests/ may not import.
var testsForbidden = set(classOtherSub, classRemote, classLegacyIntegration)

// coreForbidden is what core may not import.
var coreForbidden = set(classOtherRoot, classOtherService, classOtherSub, classRemote, classLegacyIntegration)

// forbiddenPackages are standard-library and third-party packages a layer
// may not import. A prefix also forbids its subpackages.
var forbiddenPackages = map[string][]string{
	layerRoot:      {"net/http", "database/sql", "os/exec", "modernc.org/sqlite"},
	layerService:   {"net/http", "database/sql", "os/exec", "modernc.org/sqlite"},
	layerInternal:  {"net/http", "database/sql", "os/exec", "modernc.org/sqlite"},
	layerStorage:   {"net/http", "os/exec"},
	layerTransport: {"database/sql", "os/exec", "modernc.org/sqlite"},
}

func (c *checker) checkImports(f *sourceFile) {
	for _, spec := range f.ast.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		class, target := c.classify(f.loc, importPath)
		c.checkImportName(f, spec, target)
		switch f.loc.zone {
		case zoneModule:
			if problem := moduleImportProblem(f.loc.layer, class, target); problem != "" {
				c.addAt(spec.Pos(), ruleImports, f.path, target, problem)
			}
		case zoneCore:
			if coreForbidden[class] {
				c.addAt(spec.Pos(), ruleImports, f.path, target,
					fmt.Sprintf("core may not import %s (%s)", target, describe(class)))
			}
		case zoneRemote:
			// A test of the wiring builds several modules end to end, so
			// only production files are held to one module per file.
			if class == classOtherSub && !f.test {
				owner := locate(target).module
				if locate(target).layer == layerStorage {
					c.addAt(spec.Pos(), ruleWiring, f.path, target,
						fmt.Sprintf("imports %s; only %s's service/ opens its storage", target, owner))
				}
				if f.name != owner+".go" && f.name != owner+"_test.go" {
					c.addAt(spec.Pos(), ruleRemoteWiring, f.path, target,
						fmt.Sprintf("only cmd/remote/%s.go may import %s", owner, target))
				}
			}
		default:
			if class != classOtherSub {
				break
			}
			t := locate(target)
			switch {
			case t.layer == layerStorage && !f.test:
				c.addAt(spec.Pos(), ruleWiring, f.path, target,
					fmt.Sprintf("imports %s; only %s's service/ opens its storage", target, t.module))
			case t.layer != layerStorage && !composes(f, target):
				c.addAt(spec.Pos(), ruleWiring, f.path, target,
					fmt.Sprintf("imports %s; call the module's service/ instead", target))
			}
		}
	}
}

// checkImportName keeps module imports under one name each: a module's root
// package as the module, so code reads usersettings.ErrNotFound, its service/
// as service inside the module and <module>service outside it, and a
// service/ subpackage under its folder name inside the module and as
// <module><folder> outside it, such as harnessauth. Legacy folders are exempt.
func (c *checker) checkImportName(f *sourceFile, spec *ast.ImportSpec, target string) {
	t := locate(target)
	if f.loc.zone == zoneLegacy || t.zone != zoneModule {
		return
	}
	inside := f.loc.zone == zoneModule && f.loc.module == t.module
	var want string
	switch {
	case t.layer == layerRoot:
		want = t.module
	case t.layer == layerService && t.sub != "" && inside:
		want = t.sub
	case t.layer == layerService && t.sub != "":
		want = t.module + t.sub
	case t.layer == layerService && inside:
		want = layerService
	case t.layer == layerService:
		want = t.module + layerService
	default:
		return
	}
	name := path.Base(target)
	if spec.Name != nil {
		name = spec.Name.Name
	}
	if name != want && name != "_" {
		c.addAt(spec.Pos(), ruleImportName, f.path, target, fmt.Sprintf("import %s as %s, not %s", target, want, name))
	}
}

// composes reports whether f, outside the modules and cmd/remote, may
// import a module's transport/ or integration/ (only the module's own
// service/ opens its storage/): the commands under cmd/ are composition roots,
// and a legacy test may assemble real implementations as the wiring does.
func composes(f *sourceFile, target string) bool {
	// The public test helpers build real catalogs without exposing integration
	// packages to module tests. Limit each helper to its own constructor.
	switch f.path {
	case "pkg/applicationtest/catalog.go":
		return target == modulesDir+"/applications/integration/backendhost"
	case "pkg/harnesstest/catalog.go":
		return target == modulesDir+"/harness/integration/builtin"
	}
	return strings.HasPrefix(f.loc.dir, "cmd/") || (f.test && f.loc.zone == zoneLegacy)
}

func moduleImportProblem(layer, class, target string) string {
	if class == classStd || class == classExternal {
		for _, forbidden := range forbiddenPackages[layer] {
			if target == forbidden || strings.HasPrefix(target, forbidden+"/") {
				return fmt.Sprintf("%s may not import %s", layerName(layer), target)
			}
		}
		return ""
	}
	switch layer {
	case layerUnknown:
		return "" // reported by module-layout
	case layerTests:
		if testsForbidden[class] {
			return fmt.Sprintf("%s; %s is %s", importRules[layer], target, describe(class))
		}
		return ""
	}
	allowed := allowedImports[layer]
	if allowed[class] || (strings.HasPrefix(class, "core:") && allowed["core:*"]) {
		return ""
	}
	return fmt.Sprintf("%s; %s is %s", importRules[layer], target, describe(class))
}

func layerName(layer string) string {
	return layer + "/"
}

func describe(class string) string {
	if area, ok := strings.CutPrefix(class, "core:"); ok {
		return "core/" + area
	}
	if layer, ok := strings.CutPrefix(class, "self-"); ok && layer != layerRoot {
		return "this module's " + layer + "/"
	}
	switch class {
	case "self-root":
		return "this module's constants and errors"
	case classOtherRoot:
		return "another module's constants and errors"
	case classOtherService:
		return "another module's service/"
	case classOtherSub:
		return "another module's subfolder"
	case classRemote:
		return "the server wiring"
	case classLegacyIntegration:
		return "a legacy integration in internal/integration"
	}
	return class
}

// --- names and placement ---------------------------------------------------

var (
	moduleNameRE = regexp.MustCompile(`^[a-z]+$`)
	fileNameRE   = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*\.go$`)
)

func (c *checker) checkNames(f *sourceFile) {
	if !fileNameRE.MatchString(f.name) {
		c.add(ruleFileName, f.path, "", "")
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(f.name, ".go"), "_test")
	if bannedNames[stem] {
		c.add(ruleBannedName, f.path, f.name, "")
	}

	got := f.ast.Name.Name
	base := path.Base(f.loc.dir)
	if f.loc.zone == zoneRemote {
		base = "main"
	}
	switch {
	case f.loc.zone == zoneModule && f.loc.layer == layerTests:
		if got != "tests" {
			c.addAt(f.ast.Name.Pos(), rulePackageName, f.path, got, fmt.Sprintf("package %s, want package tests", got))
		}
	case f.test && f.loc.zone == zoneModule:
		// test-placement reports tests outside tests/.
	case f.test && got == base+"_test":
	case got != base:
		c.addAt(f.ast.Name.Pos(), rulePackageName, f.path, got, fmt.Sprintf("package %s, want package %s", got, base))
	}
}

func (c *checker) checkTestPlacement(f *sourceFile) {
	switch {
	case f.test && f.loc.layer != layerTests:
		c.add(ruleTestPlacement, f.path, "", "")
	case !f.test && f.loc.layer == layerTests:
		c.add(ruleTestPlacement, f.path, "non-test file", "tests/ holds only _test.go files")
	}
}

var (
	envFuncs  = set("Getenv", "LookupEnv", "Environ", "Setenv", "Unsetenv", "Clearenv", "ExpandEnv")
	fileFuncs = set("Create", "CreateTemp", "Open", "OpenFile", "ReadFile", "ReadDir", "WriteFile",
		"Mkdir", "MkdirAll", "MkdirTemp", "Rename", "Remove", "RemoveAll", "Chmod", "Chown",
		"Symlink", "Link", "Truncate", "Stat", "Lstat")
)

func (c *checker) checkCalls(f *sourceFile) {
	names := importNames(f.ast)
	ioLayer := f.loc.zone == zoneModule && (f.loc.layer == layerService || f.loc.layer == layerInternal)
	envAllowed := f.loc.zone == zoneCore && f.loc.area == "config" ||
		f.path == "cmd/remote/main.go" || f.path == "cmd/remote/chat_migration.go"
	exitAllowed := f.path == "cmd/remote/main.go" || f.path == "cmd/remote/cli.go"

	ast.Inspect(f.ast, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		pkg, fn := qualified(names, call.Fun)
		switch {
		case pkg == "os" && envFuncs[fn] && !envAllowed:
			c.addAt(call.Pos(), ruleEnvAccess, f.path, "os."+fn, "")
		case !exitAllowed && (pkg == "os" && fn == "Exit" || pkg == "log" && strings.HasPrefix(fn, "Fatal")):
			c.addAt(call.Pos(), ruleProcessExit, f.path, pkg+"."+fn, "")
		case pkg == "os" && fileFuncs[fn] && ioLayer:
			c.addAt(call.Pos(), ruleServiceIO, f.path, "os."+fn, "")
		}
		return true
	})
}

func (c *checker) checkDecls(f *sourceFile) {
	names := importNames(f.ast)
	inModule := f.loc.zone == zoneModule
	c.checkTypesFirst(f)
	c.checkDocComments(f)
	// In constants.go and errors.go, anything else is reported under the rule
	// for that file.
	root := c.holderFile(f)
	for _, decl := range f.ast.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == "init" {
				c.addAt(d.Pos(), ruleInitFunc, f.path, "init", "")
			}
			if d.Recv != nil && len(d.Recv.List) == 1 {
				if recv := typeName(d.Recv.List[0].Type); recv != "" {
					c.methods = append(c.methods, method{f.loc.dir, f.path, recv, d.Name.Name, d.Pos()})
				}
			}
			c.addRootContent(f, root, d.Name.Name, d.Pos())
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					c.typeFiles[f.loc.dir+"."+spec.(*ast.TypeSpec).Name.Name] = f.path
				}
			}
			if !inModule {
				continue
			}
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					c.addRootContent(f, root, spec.Name.Name, spec.Pos())
				case *ast.ValueSpec:
					c.checkValueNames(f, d.Tok, spec, root)
				}
			}
			if d.Tok == token.VAR {
				c.checkPackageVars(f, d, names)
			}
		}
	}
}

// rootFile is a Go file a module folder may hold: the rule that owns it and
// what it may declare.
type rootFile struct{ rule, holds string }

var rootFiles = map[string]rootFile{
	"constants.go": {ruleConstPlacement, "constants"},
	"errors.go":    {ruleErrorPlacement, "sentinel errors"},
}

// holderFile returns the rule for f when it is a constants.go or errors.go
// that may hold the module's constants or sentinel errors: the module
// root's, and, in a module whose service/ is split into subpackages, each
// service/ and integration/<system>/ package's own.
func (c *checker) holderFile(f *sourceFile) rootFile {
	if f.loc.zone != zoneModule {
		return rootFile{}
	}
	switch {
	case f.loc.layer == layerRoot:
	case c.split[f.loc.module] && (f.loc.layer == layerService || f.loc.layer == layerIntegration):
	default:
		return rootFile{}
	}
	return rootFiles[f.name]
}

// checkValueNames keeps every constant of a module in its constants.go and
// every sentinel error in its errors.go.
func (c *checker) checkValueNames(f *sourceFile, tok token.Token, spec *ast.ValueSpec, root rootFile) {
	for _, name := range spec.Names {
		switch {
		case name.Name == "_":
		case tok == token.CONST:
			if root.rule != ruleConstPlacement {
				c.addAt(name.Pos(), ruleConstPlacement, f.path, name.Name, "")
			}
		case isErrName(name.Name):
			if root.rule != ruleErrorPlacement {
				c.addAt(name.Pos(), ruleErrorPlacement, f.path, name.Name, "")
			}
		default:
			c.addRootContent(f, root, name.Name, name.Pos())
		}
	}
}

// addRootContent reports a declaration that does not belong in constants.go
// or errors.go.
func (c *checker) addRootContent(f *sourceFile, root rootFile, name string, pos token.Pos) {
	if root.rule != "" {
		c.addAt(pos, root.rule, f.path, name, fmt.Sprintf("%s holds only %s", f.name, root.holds))
	}
}

// checkPackageVars reports package-level variables that hold mutable state.
func (c *checker) checkPackageVars(f *sourceFile, d *ast.GenDecl, names map[string]string) {
	for _, spec := range d.Specs {
		vs := spec.(*ast.ValueSpec)
		if allowedPackageVar(d, vs, names) {
			continue
		}
		for _, name := range vs.Names {
			if name.Name != "_" {
				c.addAt(name.Pos(), rulePackageState, f.path, name.Name, "")
			}
		}
	}
}

// allowedPackageVar reports whether a package-level var is one of the
// immutable forms: blank checks, //go:embed, sentinel errors, compiled regexps.
func allowedPackageVar(d *ast.GenDecl, vs *ast.ValueSpec, names map[string]string) bool {
	allBlank := true
	for _, name := range vs.Names {
		if name.Name != "_" {
			allBlank = false
		}
	}
	if allBlank || hasEmbed(d.Doc) || hasEmbed(vs.Doc) {
		return true
	}
	if len(vs.Values) == 0 || len(vs.Values) != len(vs.Names) {
		return false
	}
	for i, value := range vs.Values {
		call, ok := value.(*ast.CallExpr)
		if !ok {
			return false
		}
		pkg, fn := qualified(names, call.Fun)
		switch {
		case pkg == "regexp" && strings.HasPrefix(fn, "MustCompile"):
		case (pkg == "errors" && fn == "New") || (pkg == "fmt" && fn == "Errorf"):
			if !isErrName(vs.Names[i].Name) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func isErrName(name string) bool {
	if strings.HasPrefix(name, "Err") {
		return true
	}
	rest, ok := strings.CutPrefix(name, "err")
	return ok && rest != "" && rest[0] >= 'A' && rest[0] <= 'Z'
}

func hasEmbed(group *ast.CommentGroup) bool {
	if group == nil {
		return false
	}
	for _, comment := range group.List {
		if strings.HasPrefix(comment.Text, "//go:embed") {
			return true
		}
	}
	return false
}

// importNames maps each import's local name to its path.
func importNames(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(importPath)
		if spec.Name != nil {
			if spec.Name.Name == "_" || spec.Name.Name == "." {
				continue
			}
			name = spec.Name.Name
		}
		names[name] = importPath
	}
	return names
}

// qualified resolves pkg.Fun to the package's import path and the name.
func qualified(names map[string]string, expr ast.Expr) (pkg, name string) {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", ""
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", ""
	}
	return names[ident.Name], sel.Sel.Name
}

// --- types and their methods ---------------------------------------------

// checkTypeFiles keeps every method in the file that declares its type, so a
// type and everything it does read in one place. Files are named after their
// topic, and one file may hold several types, such as Settings and its values.
func (c *checker) checkTypeFiles() {
	for _, m := range c.methods {
		typeFile, ok := c.typeFiles[m.dir+"."+m.recv]
		if ok && m.file != typeFile {
			c.addAt(m.pos, ruleTypeFile, m.file, m.recv+"."+m.name, fmt.Sprintf("declare it in %s, with %s", path.Base(typeFile), m.recv))
		}
	}
}

// typeName returns the named type in a type expression such as Store, *Store,
// or Set[T].
func typeName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return typeName(e.X)
	case *ast.ParenExpr:
		return typeName(e.X)
	case *ast.IndexExpr:
		return typeName(e.X)
	case *ast.IndexListExpr:
		return typeName(e.X)
	}
	return ""
}

// checkTypesFirst keeps every type at the top of the file, so a reader sees
// the data before the code that works on it.
func (c *checker) checkTypesFirst(f *sourceFile) {
	seenFunc := false
	for _, decl := range f.ast.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			seenFunc = true
		case *ast.GenDecl:
			if d.Tok != token.TYPE || !seenFunc {
				continue
			}
			for _, spec := range d.Specs {
				name := spec.(*ast.TypeSpec).Name.Name
				c.addAt(spec.Pos(), ruleTypesFirst, f.path, name, fmt.Sprintf("move %s above the first function", name))
			}
		}
	}
}

// checkDocComments requires a doc comment on every function, method, and
// type. A comment that holds only directives, such as //go:embed, does not
// count. A module's constants.go and errors.go are skipped: a function or
// type there is already reported under their own rule.
func (c *checker) checkDocComments(f *sourceFile) {
	if c.holderFile(f).rule != "" {
		return
	}
	for _, decl := range f.ast.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !hasDoc(d.Doc) {
				name := d.Name.Name
				if d.Recv != nil && len(d.Recv.List) == 1 {
					name = typeName(d.Recv.List[0].Type) + "." + name
				}
				c.addAt(d.Pos(), ruleDocComment, f.path, name, fmt.Sprintf("add a comment above %s saying what it does", name))
			}
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts := spec.(*ast.TypeSpec)
				// A lone type takes the declaration's comment; in a group,
				// each type needs its own.
				if hasDoc(ts.Doc) || (len(d.Specs) == 1 && hasDoc(d.Doc)) {
					continue
				}
				c.addAt(ts.Pos(), ruleDocComment, f.path, ts.Name.Name, fmt.Sprintf("add a comment above %s saying what it is", ts.Name.Name))
			}
		}
	}
}

// hasDoc reports whether a comment has text other than directives.
func hasDoc(doc *ast.CommentGroup) bool {
	return doc != nil && strings.TrimSpace(doc.Text()) != ""
}

// --- module and folder structure -----------------------------------------

func (c *checker) checkModules() {
	for _, name := range sortedKeys(c.modules) {
		dir := modulesDir + "/" + name
		if !moduleNameRE.MatchString(name) {
			c.add(ruleModuleName, dir, name, "")
		}
		c.checkReadme(dir)
		switch {
		case !c.goDirs[dir+"/service"]:
			c.add(ruleModuleLayout, dir, "missing service/", "business logic goes in service/")
		case c.split[name]:
			// A split service/ names its entry points in the README; a
			// package that has a service.go still declares Service and New.
			for _, p := range sortedKeys(c.paths) {
				if loc := locate(path.Dir(p)); path.Base(p) == "service.go" && loc.zone == zoneModule &&
					loc.module == name && loc.layer == layerService {
					c.checkServiceEntry(p)
				}
			}
		default:
			c.checkServiceEntry(dir + "/service/service.go")
		}
		if !c.hasTests(dir + "/tests") {
			c.add(ruleModuleTests, dir, "", "no _test.go files in tests/")
		}
		if bannedNames[name] {
			c.add(ruleBannedName, dir, name, "")
		}
	}
}

// checkServiceEntry makes service/service.go the place every module starts:
// it declares the Service type and New, which returns it.
func (c *checker) checkServiceEntry(filePath string) {
	var file *sourceFile
	for _, f := range c.files {
		if f.path == filePath {
			file = f
		}
	}
	if file == nil {
		c.add(ruleServiceEntry, filePath, "missing file", "")
		return
	}
	hasType, hasNew := false, false
	for _, decl := range file.ast.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == "Service" {
					hasType = true
				}
			}
		case *ast.FuncDecl:
			results := d.Type.Results
			if d.Recv == nil && d.Name.Name == "New" && results != nil && len(results.List) > 0 &&
				typeName(results.List[0].Type) == "Service" {
				hasNew = true
			}
		}
	}
	if !hasType {
		c.add(ruleServiceEntry, filePath, "type Service", "")
	}
	if !hasNew {
		c.add(ruleServiceEntry, filePath, "func New", "New must return the Service")
	}
}

func (c *checker) checkReadme(dir string) {
	readme := dir + "/README.md"
	if !c.paths[readme] {
		c.add(ruleModuleReadme, readme, "missing", "README.md is missing")
	}
}

func (c *checker) hasTests(dir string) bool {
	for p := range c.paths {
		if path.Dir(p) == dir && strings.HasSuffix(p, "_test.go") {
			return true
		}
	}
	return false
}

func (c *checker) checkDirs() {
	for _, dir := range sortedKeys(c.goDirs) {
		loc := locate(dir)
		switch loc.zone {
		case zoneModule:
			switch loc.layer {
			case layerUnknown:
				c.add(ruleModuleLayout, dir, "", "")
			}
			for _, segment := range strings.Split(strings.TrimPrefix(dir, modulesDir+"/"), "/")[1:] {
				if bannedNames[segment] {
					c.add(ruleBannedName, dir, segment, "")
				}
			}
		case zoneCore:
			if !coreAreas[loc.area] {
				c.add(ruleCoreLayout, dir, loc.area, "")
			}
		}
	}
}

// --- small helpers --------------------------------------------------------

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, item := range items {
		m[item] = true
	}
	return m
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortViolations(vs []Violation) {
	sort.Slice(vs, func(i, j int) bool {
		if vs[i].Path != vs[j].Path {
			return vs[i].Path < vs[j].Path
		}
		if vs[i].Rule != vs[j].Rule {
			return vs[i].Rule < vs[j].Rule
		}
		return vs[i].Detail < vs[j].Detail
	})
}
