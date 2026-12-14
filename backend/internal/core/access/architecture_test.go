package access

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/futrx-com/remote.futrx.com/internal/"

// backendRoot is the repository's backend directory as seen from this
// package's directory, where `go test` runs.
const backendRoot = "../../.."

type sourceFile struct {
	path    string // slash-separated, relative to the backend directory
	dir     string
	file    *ast.File
	imports []string // import paths relative to internal/, for module imports
}

// productionSources parses every non-test Go file under the backend.
func productionSources(t *testing.T) []sourceFile {
	t.Helper()
	var files []sourceFile
	err := filepath.WalkDir(backendRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); name == "node_modules" || name == "vendors" || name == "public" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(backendRoot, path)
		source := sourceFile{path: filepath.ToSlash(relative), dir: filepath.ToSlash(filepath.Dir(relative)), file: parsed}
		for _, spec := range parsed.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if rest, ok := strings.CutPrefix(importPath, modulePath); ok {
				source.imports = append(source.imports, rest)
			}
		}
		files = append(files, source)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func importsAny(imports []string, forbidden ...string) (string, bool) {
	for _, imported := range imports {
		for _, prefix := range forbidden {
			if imported == prefix || strings.HasPrefix(imported, prefix+"/") {
				return imported, true
			}
		}
	}
	return "", false
}

// The permission domain must stay independent of the things it consults
// through ports: identity, membership, and persistence.
func TestPermissionPackageDependsOnlyOnItsOwnPorts(t *testing.T) {
	forbidden := []string{
		"service/auth", "features/user", "features/project", "service/chat",
		"stores", "transport",
	}
	for _, source := range productionSources(t) {
		if source.dir != "internal/core/access" && source.dir != "internal/core/access/policy" {
			continue
		}
		if imported, bad := importsAny(source.imports, forbidden...); bad {
			t.Errorf("%s imports %s; the permission domain must use its ports instead", source.path, imported)
		}
	}
}

// policy is the vocabulary at the bottom of the layering: it may not import
// the RBAC package or the evaluator that builds on it.
func TestPolicyImportsNoRBACParent(t *testing.T) {
	seen := false
	for _, source := range productionSources(t) {
		if source.dir != "internal/core/access/policy" {
			continue
		}
		seen = true
		if imported, bad := importsAny(source.imports, "core/access"); bad {
			t.Errorf("%s imports %s; policy must not depend on its RBAC parents", source.path, imported)
		}
	}
	if !seen {
		t.Fatal("policy package not found; the scan is not seeing the sources")
	}
}

// The evaluator is a pure function over policy: no ports, stores, or services.
func TestEvaluatorImportsOnlyPolicy(t *testing.T) {
	seen := false
	for _, source := range productionSources(t) {
		if source.dir != "internal/core/access/evaluator" {
			continue
		}
		seen = true
		for _, imported := range source.imports {
			if imported != "core/access/policy" {
				t.Errorf("%s imports %s; the evaluator may import only core/access/policy", source.path, imported)
			}
		}
	}
	if !seen {
		t.Fatal("evaluator package not found; the scan is not seeing the sources")
	}
}

// The permission package, file store included, implements the rbac contracts
// and nothing else from the application. It may use its own subpackages and
// core/storage, the file plumbing every store shares, which holds no
// application rules.
func TestPermissionPackageImportsOnlyItsSubpackagesAndStorage(t *testing.T) {
	seen := false
	for _, source := range productionSources(t) {
		if source.dir != "internal/core/access" {
			continue
		}
		seen = true
		for _, imported := range source.imports {
			if imported != "core/access/policy" && imported != "core/access/evaluator" && imported != "core/storage" {
				t.Errorf("%s imports %s; core/access may import only its subpackages and core/storage", source.path, imported)
			}
		}
	}
	if !seen {
		t.Fatal("core/access package not found; the scan is not seeing the sources")
	}
}

// A service that enforces a permission depends on the narrow authorizer and
// the permission vocabulary. It must not reach for concrete auth, handlers,
// or persistence to make an authorization decision.
func TestEnforcingServicesDoNotDependOnAuthTransportOrStores(t *testing.T) {
	forbidden := []string{"service/auth", "transport", "stores"}
	enforcing := map[string]bool{}
	sources := productionSources(t)
	for _, source := range sources {
		if !strings.HasPrefix(source.dir, "internal/service/") && source.dir != "internal/features/project/service" {
			continue
		}
		if slices.Contains(source.imports, "core/access") {
			enforcing[source.dir] = true
		}
	}
	if !enforcing["internal/features/project/service"] {
		t.Fatal("expected the project service to be an enforcing service; the scan is not seeing the imports")
	}
	for _, source := range sources {
		if !enforcing[source.dir] {
			continue
		}
		if imported, bad := importsAny(source.imports, forbidden...); bad {
			t.Errorf("%s imports %s; an enforcing service must depend on the narrow Authorizer instead", source.path, imported)
		}
	}
}

// Only reviewed entry points may mint a system actor or attach an actor to a
// context. Adding a caller means adding it here, which puts it in review.
func TestActorConstructorsAreCalledOnlyFromReviewedEntryPoints(t *testing.T) {
	allowed := map[string][]string{
		"ContextWithSystemActor": {
			"cmd/upgrade-workspaces/main.go",                        // root-run fleet maintenance has no user actor
			"internal/features/push/service/audience.go",            // notification fan-out reads members
			"internal/features/harness/integration/runner/quota.go", // internal quota sampling, outward reads are filtered
			"internal/service/harness_project_resolver.go",          // agent runs start containers from background contexts
			"internal/service/services.go",                          // application container readiness
			"internal/service/user_removal_cleanup.go",              // removing a user revokes their access
			"internal/core/access/service.go",                       // RemoveUserPolicy cleanup
		},
		"SystemActor": {
			"internal/core/access/actor.go",
		},
		"ContextWithActor": {
			"internal/features/run/service/run.go",                 // authenticated transport or persisted application owner
			"internal/features/applications/service/agent_tool.go", // acts as the user an agent grant was issued to, authenticated by agentRuntime.authorize
			"internal/features/previewaccess/service/service.go",   // validates the forward-auth session
			"internal/core/transport/middleware/auth.go",           // attaches the authenticated session's actor, also on application origins
			"internal/core/access/actor.go",
		},
	}

	found := map[string][]string{}
	for _, source := range productionSources(t) {
		ast.Inspect(source.file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			var name string
			switch fun := call.Fun.(type) {
			case *ast.SelectorExpr:
				name = fun.Sel.Name
			case *ast.Ident:
				name = fun.Name
			}
			if _, guarded := allowed[name]; guarded {
				if !slices.Contains(found[name], source.path) {
					found[name] = append(found[name], source.path)
				}
			}
			return true
		})
	}

	for name, callers := range found {
		for _, caller := range callers {
			if !slices.Contains(allowed[name], caller) {
				t.Errorf("%s calls %s; only reviewed entry points may (see architecture_test.go)", caller, name)
			}
		}
	}
	for name, callers := range allowed {
		for _, caller := range callers {
			if !slices.Contains(found[name], caller) {
				t.Errorf("%s is allowlisted to call %s but does not; remove the stale entry", caller, name)
			}
		}
	}
}

// runtimeDefinitionMutations is the reviewed allowlist of operations that
// change the permission catalog at runtime. ReplaceApplicationDefinitions is
// the only one: it swaps the application overlay, and
// TestReplaceApplicationDefinitionsRejectsInvalidAndChangesNothing in
// overlay_test.go proves it accepts nothing outside the "app." namespace.
var runtimeDefinitionMutations = []string{"ReplaceApplicationDefinitions"}

// hasMutatingVerb reports whether a method name starts with a verb that
// changes state, as opposed to reading definitions.
func hasMutatingVerb(name string) bool {
	for _, verb := range []string{"Replace", "Set", "Add", "Put", "Register", "Create", "Define", "Update", "Delete", "Remove", "Clear", "Reset", "Load"} {
		if strings.HasPrefix(name, verb) {
			return true
		}
	}
	return false
}

// There is deliberately no runtime way to create a code-owned permission
// definition. The one runtime catalog mutation is the allowlisted application
// overlay replacement.
func TestNoRuntimeOperationCreatesPermissionDefinitions(t *testing.T) {
	foundMutations := map[string]int{}
	for _, source := range productionSources(t) {
		if !strings.HasPrefix(source.path, "internal/core/access/") &&
			!strings.HasPrefix(source.path, "internal/stores/filepermissions/") {
			continue
		}
		ast.Inspect(source.file, func(node ast.Node) bool {
			decl, ok := node.(*ast.FuncDecl)
			if !ok {
				return true
			}
			if decl.Recv != nil && strings.Contains(strings.ToLower(decl.Name.Name), "definition") &&
				hasMutatingVerb(decl.Name.Name) {
				foundMutations[decl.Name.Name]++
				if !slices.Contains(runtimeDefinitionMutations, decl.Name.Name) {
					t.Errorf("%s declares %s; the only runtime definition mutation is %v",
						source.path, decl.Name.Name, runtimeDefinitionMutations)
				}
				return true
			}
			name := strings.ToLower(decl.Name.Name)
			if (strings.Contains(name, "create") || strings.Contains(name, "register") || strings.Contains(name, "define")) &&
				strings.Contains(name, "permission") {
				t.Errorf("%s declares %s; permission definitions are created only in code", source.path, decl.Name.Name)
			}
			return true
		})
	}
	// Registry and Service each expose the allowlisted mutation once.
	for _, name := range runtimeDefinitionMutations {
		if foundMutations[name] != 2 {
			t.Errorf("%s declared %d times in core/access, want 2 (Registry and Service)", name, foundMutations[name])
		}
	}
}

// The overlay pointer is swapped in exactly one place, so no other code can
// publish application definitions that skipped validation.
func TestApplicationOverlayIsStoredOnlyByReplaceApplicationDefinitions(t *testing.T) {
	stores := 0
	for _, source := range productionSources(t) {
		for _, decl := range source.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Store" {
					return true
				}
				if inner, ok := sel.X.(*ast.SelectorExpr); !ok || inner.Sel.Name != "overlay" {
					return true
				}
				stores++
				if fn.Name.Name != "ReplaceApplicationDefinitions" || !strings.HasPrefix(source.path, "internal/core/access/") {
					t.Errorf("%s stores the application overlay in %s; only Registry.ReplaceApplicationDefinitions may", source.path, fn.Name.Name)
				}
				return true
			})
		}
	}
	if stores != 1 {
		t.Errorf("overlay.Store called %d times, want exactly 1", stores)
	}
}
