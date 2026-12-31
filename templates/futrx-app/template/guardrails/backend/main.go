// Reads the backend's code and prints what breaks the rules in guardrails/README.md, as JSON.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type finding struct {
	Rule    string `json:"rule"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type file struct {
	path    string // From the backend folder, with slashes.
	tree    *ast.File
	imports map[string]string // The name used in this file, and the package.
	test    bool
}

type checker struct {
	root     string
	set      *token.FileSet
	files    []*file
	consts   map[string]map[string]bool // Names of constants, per folder.
	tables   map[string]string          // Who creates each table.
	findings []finding
}

const (
	inside  = "app/internal/"
	modules = "app/internal/modules/"
)

// What a layer inside a module may import from its own module.
var layers = map[string][]string{
	"types": {}, "storage": {"types"}, "service": {"types"}, "transport": {"service", "types"},
	"tests": {"", "types", "storage", "service", "transport"}, "": {"types", "storage", "service", "transport"},
}

// Calls that belong in one place.
var onlyIn = []struct {
	rule, pkg string
	names     []string
	allowed   []string
	message   string
}{
	{"timers", "time", []string{"NewTicker", "Tick", "AfterFunc", "After", "Sleep", "NewTimer"}, []string{"internal/core/schedule/", "internal/core/process/", "internal/core/httpapi/connection.go"}, "Register a job with app.Schedule instead of making a timer"},
	{"environment", "os", []string{"Getenv", "LookupEnv", "Environ"}, []string{"internal/core/config/"}, "Only core/config reads the environment. Add a field to Config"},
	{"stopping", "os", []string{"Exit"}, []string{"cmd/"}, "Return an error. Only cmd stops the app"},
	{"stopping", "log", []string{"Fatal", "Fatalf", "Fatalln"}, []string{"cmd/"}, "Return an error. Only cmd stops the app"},
}

var packagesOnlyIn = []struct {
	rule, pkg string
	allowed   []string
	message   string
}{
	{"push", "github.com/SherClockHolmes/webpush-go", []string{"internal/modules/notifications/"}, "Use app.Schedule.Notify to send a notification"},
	{"programs", "os/exec", []string{"internal/core/process/"}, "Start other programs through core/process, which limits their time and what they can see"},
	{"network", "github.com/coder/websocket", []string{"internal/core/httpapi/", "internal/core/testkit/"}, "Use Routes.Socket, which keeps the connection healthy and closes it when the app stops"},
	{"sql", "modernc.org/sqlite", []string{"internal/core/database/"}, "Only core/database opens the database"},
}

var (
	createTable = regexp.MustCompile(`(?i)CREATE\s+(?:VIRTUAL\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?"?([a-z_][a-z0-9_]*)`)
	usesTable   = regexp.MustCompile(`(?:FROM|INTO|UPDATE|JOIN|TABLE)\s+"?([a-z_][a-z0-9_]*)`)
	looksSQL    = regexp.MustCompile(`(?s)^\s*(SELECT|INSERT|UPDATE|DELETE|WITH|CREATE|ALTER|DROP|REPLACE)\s`)
)

func main() {
	check := &checker{root: os.Args[1], set: token.NewFileSet(), consts: map[string]map[string]bool{}, tables: map[string]string{}, findings: []finding{}}
	if err := check.run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(check.findings)
}

func (c *checker) run() error {
	if err := c.read(); err != nil {
		return err
	}
	for _, file := range c.files {
		c.checkImports(file)
		c.checkCode(file)
	}
	return c.checkModules()
}

func (c *checker) report(rule, file string, position token.Pos, message string) {
	line := 1
	if position.IsValid() {
		line = c.set.Position(position).Line
	}
	c.findings = append(c.findings, finding{rule, "backend/" + file, line, message})
}

func (c *checker) read() error {
	return filepath.WalkDir(c.root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(c.root, full)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		if strings.HasSuffix(name, ".sql") {
			text, err := os.ReadFile(full)
			for _, found := range createTable.FindAllStringSubmatch(string(text), -1) {
				c.addTable(strings.ToLower(found[1]), name)
			}
			return err
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		tree, err := parser.ParseFile(c.set, full, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		file := &file{path: name, tree: tree, imports: map[string]string{}, test: strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "internal/core/testkit/")}
		for _, item := range tree.Imports {
			target, _ := strconv.Unquote(item.Path.Value)
			local := path.Base(target)
			if item.Name != nil {
				local = item.Name.Name
			}
			file.imports[local] = target
		}
		folder := path.Dir(name)
		for _, declaration := range tree.Decls {
			if group, ok := declaration.(*ast.GenDecl); ok && group.Tok == token.CONST {
				for _, spec := range group.Specs {
					for _, name := range spec.(*ast.ValueSpec).Names {
						c.addConst(folder, name.Name)
					}
				}
			}
		}
		ast.Inspect(tree, func(node ast.Node) bool {
			if text, ok := textOf(node); ok {
				for _, found := range createTable.FindAllStringSubmatch(text, -1) {
					if !file.test {
						c.addTable(strings.ToLower(found[1]), name)
					}
				}
			}
			return true
		})
		c.files = append(c.files, file)
		return nil
	})
}

func (c *checker) addConst(folder, name string) {
	if c.consts[folder] == nil {
		c.consts[folder] = map[string]bool{}
	}
	c.consts[folder][name] = true
}

// A module or core package owns the tables it creates.
func ownerOf(name string) string {
	parts := strings.Split(name, "/")
	return strings.Join(parts[:min(3, len(parts)-1)], "/")
}

func (c *checker) addTable(table, file string) {
	owner := ownerOf(file)
	if other, taken := c.tables[table]; taken && other != owner {
		c.report("tables", file, token.NoPos, fmt.Sprintf("Table %s already belongs to %s", table, other))
		return
	}
	c.tables[table] = owner
}

// Splits internal/modules/notes/service/x.go into "notes" and "service".
func place(name string) (module, layer string) {
	parts := strings.Split(name, "/")
	if len(parts) < 4 || parts[0] != "internal" || parts[1] != "modules" {
		return "", ""
	}
	if len(parts) > 4 {
		layer = parts[3]
	}
	return parts[2], layer
}

func (c *checker) checkImports(file *file) {
	module, layer := place(file.path)
	for _, item := range file.tree.Imports {
		target, _ := strconv.Unquote(item.Path.Value)
		at := item.Pos()
		for _, rule := range packagesOnlyIn {
			if target == rule.pkg && !allowed(file.path, rule.allowed) {
				c.report(rule.rule, file.path, at, rule.message)
			}
		}
		if target == "database/sql" && !file.test && layer != "storage" && module != "" {
			c.report("sql", file.path, at, "Only the storage layer talks to the database")
		}
		if strings.HasPrefix(file.path, "internal/core/") && strings.HasPrefix(target, modules) {
			c.report("layers", file.path, at, "core must not know any module. Let the module register itself")
		}
		if module == "" || !strings.HasPrefix(target, modules) {
			if module != "" && strings.HasPrefix(target, inside+"core/testkit") && !file.test {
				c.report("layers", file.path, at, "testkit is only for tests")
			}
			continue
		}
		other, part, _ := strings.Cut(strings.TrimPrefix(target, modules), "/")
		if other != module {
			if part != "" {
				c.report("layers", file.path, at, fmt.Sprintf("Import %s itself, not its %s layer", other, part))
			}
			continue
		}
		if may, known := layers[layer]; known && !slices.Contains(may, part) && part != layer {
			c.report("layers", file.path, at, fmt.Sprintf("%s must not import %s. The way is transport, service, types, and storage fills in what service asks for", named(layer), named(part)))
		}
	}
}

func named(layer string) string {
	if layer == "" {
		return "module.go"
	}
	return layer
}

func allowed(name string, places []string) bool {
	return slices.ContainsFunc(places, func(place string) bool { return strings.HasPrefix(name, place) })
}

func textOf(node ast.Node) (string, bool) {
	literal, ok := node.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(literal.Value)
	return text, err == nil
}

func (c *checker) checkCode(file *file) {
	for _, declaration := range file.tree.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && function.Name.Name == "init" {
			c.report("init", file.path, function.Pos(), "No init functions. Start things in module.go, where they can be seen")
		}
	}
	if file.test {
		return
	}
	_, layer := place(file.path)
	ast.Inspect(file.tree, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			owner, ok := node.X.(*ast.Ident)
			if !ok {
				return true
			}
			for _, rule := range onlyIn {
				if file.imports[owner.Name] == rule.pkg && slices.Contains(rule.names, node.Sel.Name) && !allowed(file.path, rule.allowed) {
					c.report(rule.rule, file.path, node.Pos(), rule.message)
				}
			}
		case *ast.CallExpr:
			c.checkQuery(file, node)
		case *ast.BasicLit:
			text, ok := textOf(node)
			if !ok || !looksSQL.MatchString(text) && layer != "storage" {
				return true
			}
			if looksSQL.MatchString(text) && layer != "storage" && strings.HasPrefix(file.path, "internal/modules/") {
				c.report("sql", file.path, node.Pos(), "SQL belongs in the storage layer")
			}
			for _, found := range usesTable.FindAllStringSubmatch(text, -1) {
				if owner, known := c.tables[found[1]]; known && owner != ownerOf(file.path) {
					c.report("tables", file.path, node.Pos(), fmt.Sprintf("Table %s belongs to %s. Ask that module for what you need", found[1], owner))
				}
			}
		}
		return true
	})
}

var queries = map[string]int{"Query": 0, "QueryRow": 0, "Exec": 0, "Prepare": 0, "QueryContext": 1, "QueryRowContext": 1, "ExecContext": 1, "PrepareContext": 1}

// SQL has to be a fixed text. Values go in as ? so nobody can type their way into the database.
func (c *checker) checkQuery(file *file, call *ast.CallExpr) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	at, known := queries[selector.Sel.Name]
	if !known || len(call.Args) <= at || strings.HasPrefix(file.path, "internal/core/database/") {
		return
	}
	if !c.fixed(path.Dir(file.path), call.Args[at]) {
		c.report("sql", file.path, call.Args[at].Pos(), "Write SQL as a fixed text and pass values with ?")
	}
}

func (c *checker) fixed(folder string, part ast.Expr) bool {
	switch part := part.(type) {
	case *ast.BasicLit:
		return true
	case *ast.Ident:
		return c.consts[folder][part.Name]
	case *ast.BinaryExpr:
		return c.fixed(folder, part.X) && c.fixed(folder, part.Y)
	case *ast.ParenExpr:
		return c.fixed(folder, part.X)
	}
	return false
}

func (c *checker) checkModules() error {
	wiring, err := os.ReadFile(filepath.Join(c.root, "cmd", "app", "modules.go"))
	if err != nil {
		return err
	}
	folders, err := os.ReadDir(filepath.Join(c.root, "internal", "modules"))
	if err != nil {
		return err
	}
	for _, folder := range folders {
		name := "internal/modules/" + folder.Name()
		if !folder.IsDir() {
			c.report("modules", name, token.NoPos, "Only module folders belong here")
			continue
		}
		for file, message := range map[string]string{"README.md": "Say what this module does and owns, in README.md", "module.go": "A module starts in module.go"} {
			if _, err := os.Stat(filepath.Join(c.root, name, file)); err != nil {
				c.report("modules", name, token.NoPos, message)
			}
		}
		if tests, _ := filepath.Glob(filepath.Join(c.root, name, "tests", "*_test.go")); len(tests) == 0 {
			c.report("modules", name, token.NoPos, "Add tests in tests/")
		}
		if !strings.Contains(string(wiring), folder.Name()+".Module()") {
			c.report("modules", name, token.NoPos, "This module is not in cmd/app/modules.go, so it never starts")
		}
		parts, _ := os.ReadDir(filepath.Join(c.root, name))
		for _, part := range parts {
			if _, known := layers[part.Name()]; part.IsDir() && !known {
				c.report("modules", name+"/"+part.Name(), token.NoPos, "The layers are types, service, storage, transport and tests")
			}
		}
	}
	return nil
}
