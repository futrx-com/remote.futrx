package main

// Rule IDs are stored in the baseline. Rename one only together with every
// baseline entry that uses it.
const (
	ruleLegacyFreeze   = "legacy-freeze"
	ruleImports        = "imports"
	ruleWiring         = "wiring"
	ruleImportName     = "import-name"
	ruleRemoteWiring   = "app-wiring"
	ruleModuleLayout   = "module-layout"
	ruleModuleName     = "module-name"
	ruleModuleReadme   = "module-readme"
	ruleModuleTests    = "module-tests"
	ruleTestPlacement  = "test-placement"
	ruleServiceIO      = "service-io"
	ruleEnvAccess      = "env-access"
	ruleProcessExit    = "process-exit"
	ruleInitFunc       = "init-func"
	rulePackageState   = "package-state"
	ruleConstPlacement = "const-placement"
	ruleErrorPlacement = "error-placement"
	ruleTypeFile       = "type-file"
	ruleTypesFirst     = "types-first"
	ruleServiceEntry   = "service-entry"
	ruleDocComment     = "doc-comment"
	ruleFileName       = "file-name"
	ruleBannedName     = "banned-name"
	rulePackageName    = "package-name"
	ruleCoreLayout     = "core-layout"
)

type rule struct {
	title string
	fix   string
	// section and quote are the heading in the backend guardrails README and
	// the sentence of it the rule enforces, quoted in pull request comments.
	// checkGuideQuotes fails when the README no longer contains the sentence.
	section string
	quote   string
}

// ruleOrder is the order rules appear in reports and in the backend guardrails README.
var ruleOrder = []string{
	ruleImports, ruleWiring, ruleRemoteWiring, ruleImportName,
	ruleModuleLayout, ruleModuleName, ruleModuleReadme,
	ruleModuleTests, ruleTestPlacement,
	ruleServiceIO, ruleEnvAccess, ruleProcessExit, ruleInitFunc, rulePackageState,
	ruleConstPlacement, ruleErrorPlacement, ruleTypeFile, ruleTypesFirst, ruleServiceEntry,
	ruleDocComment,
	ruleFileName, ruleBannedName, rulePackageName, ruleCoreLayout, ruleLegacyFreeze,
}

var rules = map[string]rule{
	ruleImports: {
		"import crosses a layer boundary",
		"See the import table in the backend guardrails. Reach another module through its service/ package, and storage only through your own service/.",
		"Imports",
		"Imports point inward, toward `service/` and the module root.",
	},
	ruleWiring: {
		"a module's subfolder is imported outside its service or the wiring",
		"Only the module's own service/ (and tests) imports its storage/: the service opens its stores, so the wiring calls the service's Open. Only the composition roots may import transport/ or integration/: commands under cmd/ and the catalog test helpers listed in the guardrails. Call the module's service/ instead.",
		"Imports",
		"Only the module's own `service/` imports its `storage/`, and only the wiring imports its `transport/` or `integration/`; everyone else calls its `service/`.",
	},
	ruleImportName: {
		"a module package imported under another name",
		"Import a module's root package as <name>, so code reads usersettings.ErrNotFound. Import its service/ as service inside the module and as <name>service outside it, and a service/ subpackage under its folder name inside the module and as <name><folder>, such as harnessauth, outside it.",
		"Modules",
		"`constants.go` and `errors.go` are package `<name>`, and every layer imports it under that name.",
	},
	ruleRemoteWiring: {
		"a server file wires another module",
		"cmd/remote/<module>.go imports only that module's subfolders. Pass other modules in as their *Service. Test files in cmd/remote, which test the wiring end to end, may import any module's subfolders.",
		"Imports",
		"`cmd/remote/<module>.go` imports only that module's subfolders.",
	},
	ruleModuleLayout: {
		"unexpected folder or Go file in a module",
		"A module holds README.md, constants.go, errors.go, files declaring its data types, and the folders service/ (optionally split into service/<name>/ subpackages, one level deep), storage/, transport/, integration/<system>/, internal/, tests/, and testdata/. Every module has service/. Make a sub-module a sibling module.",
		"Modules",
		"The module folder itself holds only these folders, the README, `constants.go`, `errors.go`, and the files declaring the data types its layers share.",
	},
	ruleModuleName: {
		"module folder name is not lowercase letters",
		"Name the folder with lowercase letters only, singular, matching its package name.",
		"Modules",
		"Name a module folder with lowercase letters, singular.",
	},
	ruleModuleReadme: {
		"module README is missing",
		"Add README.md describing what the module owns, where it keeps data, its routes, and what it depends on.",
		"Modules",
		"What the module owns, where it keeps data, its routes, and what it depends on.",
	},
	ruleModuleTests: {
		"module has no tests",
		"Add tests in internal/modules/<name>/tests/ (package tests).",
		"Tests and coverage",
		"A module's tests live in `tests/` and test it through its exported API.",
	},
	ruleTestPlacement: {
		"test file outside tests/",
		"A module's tests live in internal/modules/<name>/tests/, and that folder holds only _test.go files.",
		"Modules",
		"Every test for the module, as package `tests`. Only `_test.go` files.",
	},
	ruleServiceIO: {
		"disk access in business logic",
		"Move file and database access out of service/ into the module's storage/.",
		"Modules",
		"Keep disk access out of `service/`; it goes in `storage/`.",
	},
	ruleEnvAccess: {
		"environment read outside configuration or command startup",
		"Read environment variables in core/config and pass values in through the module's Config.",
		"Modules",
		"Keep modules free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	ruleProcessExit: {
		"process exit outside cmd/",
		"Return errors to the command entry point. In cmd/remote only main.go and cli.go may exit the process.",
		"Modules",
		"Keep modules free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	ruleInitFunc: {
		"init() function",
		"Register explicitly from the wiring instead.",
		"Modules",
		"Keep modules free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	rulePackageState: {
		"mutable package-level variable",
		"Keep state on a struct the service owns. Allowed: sentinel errors, var _ checks, regexp.MustCompile, and //go:embed.",
		"Modules",
		"Keep modules free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	ruleConstPlacement: {
		"constant declared outside the module's constants.go",
		"Declare every constant of the module in constants.go at the top of the module folder. A module whose service/ is split into subpackages may instead declare them in the constants.go of the service/ or integration/<system>/ package that uses them. constants.go holds only constants.",
		"Modules",
		"Every constant of the module, from any layer, such as its route and theme names.",
	},
	ruleErrorPlacement: {
		"sentinel error declared outside the module's errors.go",
		"Declare every sentinel error of the module (Err... variables) in errors.go at the top of the module folder. A module whose service/ is split into subpackages may instead declare them in the errors.go of the service/ or integration/<system>/ package that returns them. errors.go holds only sentinel errors.",
		"Modules",
		"Every sentinel error of the module (`Err...`), from any layer.",
	},
	ruleTypeFile: {
		"a method is not in the file of its type",
		"Declare every method in the same file as its type. Group files by topic, not one file per type: Settings and its values such as Theme share settings.go. Test files are exempt.",
		"Modules",
		"Every method is in the same file as its type.",
	},
	ruleTypesFirst: {
		"type declared after a function",
		"Declare every type at the top of the file, before the first function: the main type first, then the interfaces and small types it uses. Constructors and methods follow. Test files are exempt.",
		"Modules",
		"Every type, before the first function: the main struct first, then the interfaces and small types it uses.",
	},
	ruleServiceEntry: {
		"service/service.go does not declare Service and New",
		"Every module's service/service.go declares the Service struct, the interfaces it needs, and New, which returns the Service. It is where a reader starts. When service/ is split into subpackages, the README names each package's entry point instead, and any service.go still declares Service and New.",
		"Modules",
		"Every module has `service/service.go` with the `Service` struct, the interfaces it needs, and `New`",
	},
	ruleDocComment: {
		"function or type without a doc comment",
		"Write a comment directly above every function, method, and type that says what it is or does, starting with its name: \"// Get returns the user's settings.\" Test files are exempt.",
		"Modules",
		"Every function, method, and type has a doc comment directly above it that says what it is or does, starting with its name",
	},
	ruleFileName: {
		"file name is not lowercase snake_case",
		"Name Go files in lowercase snake_case, such as project_access.go.",
		"Modules",
		"Name Go files in lowercase snake_case, after what they do",
	},
	ruleBannedName: {
		"generic file or folder name",
		"Name files and folders after what they do, not util, helper, common, misc, shared, base, model(s), port(s), or services. Put types in the file for their topic and declare an interface next to the code that uses it.",
		"Modules",
		"`util`, `helper`, `common`, `misc`, `shared`, `base`, `model(s)`, `port(s)`, and `services` are not allowed.",
	},
	rulePackageName: {
		"package name does not match its folder",
		"Use package main in cmd/remote, package tests in a module's tests/ folder, and the folder name elsewhere.",
		"Modules",
		"A package is named after its folder; a module's `tests/` folder is package `tests`.",
	},
	ruleCoreLayout: {
		"unknown core area",
		"core/ contains only access/, audit/, config/, events/, lxd/, output/, storage/, transport/, and version/.",
		"Core",
		"`internal/core/` holds the mechanisms modules share and the event streams they publish to each other, never a module's rules.",
	},
	ruleLegacyFreeze: {
		"Go file in a legacy folder",
		"Put new backend code in internal/modules/<name>/ or internal/core/. The legacy internal/integration/ directory is frozen.",
		"Where code goes",
		"The legacy `internal/integration/` directory is frozen. Do not add Go files there.",
	},
}

var coreAreas = map[string]bool{"access": true, "audit": true, "config": true, "events": true, "lxd": true, "output": true, "storage": true, "transport": true, "version": true}

var bannedNames = map[string]bool{
	"util": true, "utils": true, "helper": true, "helpers": true, "common": true,
	"misc": true, "shared": true, "base": true, "model": true, "models": true,
	"port": true, "ports": true, "services": true,
}
