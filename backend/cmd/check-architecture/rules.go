package main

// Rule IDs are stored in the baseline. Rename one only together with every
// baseline entry that uses it.
const (
	ruleLegacyFreeze   = "legacy-freeze"
	ruleImports        = "imports"
	ruleWiring         = "wiring"
	ruleImportName     = "import-name"
	ruleAppWiring      = "app-wiring"
	ruleFeatureLayout  = "feature-layout"
	ruleFeatureName    = "feature-name"
	ruleFeatureReadme  = "feature-readme"
	ruleFeatureTests   = "feature-tests"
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
}

// ruleOrder is the order rules appear in reports and in backend/GUARDRAILS.md.
var ruleOrder = []string{
	ruleImports, ruleWiring, ruleAppWiring, ruleImportName,
	ruleFeatureLayout, ruleFeatureName, ruleFeatureReadme,
	ruleFeatureTests, ruleTestPlacement,
	ruleServiceIO, ruleEnvAccess, ruleProcessExit, ruleInitFunc, rulePackageState,
	ruleConstPlacement, ruleErrorPlacement, ruleTypeFile, ruleTypesFirst, ruleServiceEntry,
	ruleDocComment,
	ruleFileName, ruleBannedName, rulePackageName, ruleCoreLayout, ruleLegacyFreeze,
}

var rules = map[string]rule{
	ruleImports: {
		"import crosses a layer boundary",
		"See the import table in backend/GUARDRAILS.md. Reach another feature through its service/ package, and storage only through your own service/.",
	},
	ruleWiring: {
		"a feature's subfolder is imported outside the wiring",
		"Only internal/app (and, until it exists, internal/service, internal/stores, and internal/transport) and the offline cmd/usage-rebuild command may import storage/, transport/, or integration/. Call the feature's service/ instead.",
	},
	ruleImportName: {
		"a feature package imported under another name",
		"Import a feature's root package as <name>, so code reads usersettings.ErrNotFound. Import its service/ as service inside the feature and as <name>service outside it, and a service/ subpackage under its folder name inside the feature and as <name><folder>, such as harnessauth, outside it.",
	},
	ruleAppWiring: {
		"an app file wires another feature",
		"internal/app/<feature>.go imports only that feature's subfolders. Pass other features in as their *Service.",
	},
	ruleFeatureLayout: {
		"unexpected folder or Go file in a feature",
		"A feature holds only README.md, constants.go, errors.go, and the folders service/ (optionally split into service/<name>/ subpackages, one level deep), storage/, transport/, integration/<system>/, internal/, tests/, and testdata/. Every feature has service/. Make a sub-feature a sibling feature.",
	},
	ruleFeatureName: {
		"feature folder name is not lowercase letters",
		"Name the folder with lowercase letters only, singular, matching its package name.",
	},
	ruleFeatureReadme: {
		"feature README is missing",
		"Add README.md describing what the feature owns, where it keeps data, its routes, and what it depends on.",
	},
	ruleFeatureTests: {
		"feature has no tests",
		"Add tests in features/<name>/tests/ (package tests). Features listed in colocatedTests keep their tests beside the code instead.",
	},
	ruleTestPlacement: {
		"test file outside tests/",
		"A feature's tests live in features/<name>/tests/, and that folder holds only _test.go files. Features listed in colocatedTests keep their tests beside the code instead.",
	},
	ruleServiceIO: {
		"disk access in business logic",
		"Move file and database access out of service/ into the feature's storage/.",
	},
	ruleEnvAccess: {
		"environment read outside core/config",
		"Read environment variables in core/config and pass values in through the feature's Config.",
	},
	ruleProcessExit: {
		"process exit outside cmd/",
		"Return an error; only cmd/ may exit the process.",
	},
	ruleInitFunc: {
		"init() function",
		"Register explicitly from the wiring instead.",
	},
	rulePackageState: {
		"mutable package-level variable",
		"Keep state on a struct the service owns. Allowed: sentinel errors, var _ checks, regexp.MustCompile, and //go:embed.",
	},
	ruleConstPlacement: {
		"constant declared outside the feature's constants.go",
		"Declare every constant of the feature in constants.go at the top of the feature folder. A feature whose service/ is split into subpackages may instead declare them in the constants.go of the service/ or integration/<system>/ package that uses them. constants.go holds only constants.",
	},
	ruleErrorPlacement: {
		"sentinel error declared outside the feature's errors.go",
		"Declare every sentinel error of the feature (Err... variables) in errors.go at the top of the feature folder. A feature whose service/ is split into subpackages may instead declare them in the errors.go of the service/ or integration/<system>/ package that returns them. errors.go holds only sentinel errors.",
	},
	ruleTypeFile: {
		"a method is not in the file of its type",
		"Declare every method in the same file as its type. Group files by topic, not one file per type: Settings and its values such as Theme share settings.go. Test files are exempt.",
	},
	ruleTypesFirst: {
		"type declared after a function",
		"Declare every type at the top of the file, before the first function: the main type first, then the interfaces and small types it uses. Constructors and methods follow. Test files are exempt.",
	},
	ruleServiceEntry: {
		"service/service.go does not declare Service and New",
		"Every feature's service/service.go declares the Service struct, the interfaces it needs, and New, which returns the Service. It is where a reader starts. When service/ is split into subpackages, the README names each package's entry point instead, and any service.go still declares Service and New.",
	},
	ruleDocComment: {
		"function or type without a doc comment",
		"Write a comment directly above every function, method, and type that says what it is or does, starting with its name: \"// Get returns the user's settings.\" Test files are exempt.",
	},
	ruleFileName: {
		"file name is not lowercase snake_case",
		"Name Go files in lowercase snake_case, such as project_access.go.",
	},
	ruleBannedName: {
		"generic file or folder name",
		"Name files and folders after what they do, not util, helper, common, misc, shared, base, model(s), port(s), or services. Put types in the file for their topic and declare an interface next to the code that uses it.",
	},
	rulePackageName: {
		"package name does not match its folder",
		"Use the folder name as the package name. A feature's tests/ folder is package tests.",
	},
	ruleCoreLayout: {
		"unknown core area",
		"core/ contains only access/, audit/, config/, events/, storage/, and transport/.",
	},
	ruleLegacyFreeze: {
		"Go file in a legacy folder",
		"Put new backend code in internal/features/<name>/ or internal/core/. Legacy folders only shrink as features move out.",
	},
}

// colocatedTests are the features whose tests stay beside the code they test,
// in its own package, instead of in tests/. harness tests unexported parsers
// and protocol handling that the feature does not export; its README lists
// this under "Known exceptions".
var colocatedTests = map[string]bool{"harness": true}

var coreAreas = map[string]bool{"access": true, "audit": true, "config": true, "events": true, "storage": true, "transport": true}

var bannedNames = map[string]bool{
	"util": true, "utils": true, "helper": true, "helpers": true, "common": true,
	"misc": true, "shared": true, "base": true, "model": true, "models": true,
	"port": true, "ports": true, "services": true,
}

// legacyWiring are the composition packages that predate internal/app. They
// may import feature subfolders until internal/app replaces them.
var legacyWiring = map[string]bool{
	"internal/service":   true,
	"internal/stores":    true,
	"internal/transport": true,
	// usage-rebuild is a separate offline command that builds the usage
	// service on its own store, so it is its own composition root.
	"cmd/usage-rebuild": true,
}
