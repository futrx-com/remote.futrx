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
	// section and quote are the heading in the backend guardrails README and
	// the sentence of it the rule enforces, quoted in pull request comments.
	// checkGuideQuotes fails when the README no longer contains the sentence.
	section string
	quote   string
}

// ruleOrder is the order rules appear in reports and in the backend guardrails README.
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
		"See the import table in the backend guardrails. Reach another feature through its service/ package, and storage only through your own service/.",
		"Imports",
		"Imports point inward, toward `service/` and the feature root.",
	},
	ruleWiring: {
		"a feature's subfolder is imported outside its service or the wiring",
		"Only the feature's own service/ (and tests) imports its storage/: the service opens its stores, so the wiring calls the service's Open. Only the composition roots may import transport/ or integration/: the commands under cmd/, internal/app, and internal/service, which still builds the services, plus tests outside the features. Call the feature's service/ instead.",
		"Imports",
		"Only the feature's own `service/` imports its `storage/`, and only the wiring imports its `transport/` or `integration/`; everyone else calls its `service/`.",
	},
	ruleImportName: {
		"a feature package imported under another name",
		"Import a feature's root package as <name>, so code reads usersettings.ErrNotFound. Import its service/ as service inside the feature and as <name>service outside it, and a service/ subpackage under its folder name inside the feature and as <name><folder>, such as harnessauth, outside it.",
		"Features",
		"`constants.go` and `errors.go` are package `<name>`, and every layer imports it under that name.",
	},
	ruleAppWiring: {
		"an app file wires another feature",
		"internal/app/<feature>.go imports only that feature's subfolders. Pass other features in as their *Service. Test files in internal/app, which test the wiring end to end, may import any feature's subfolders.",
		"Imports",
		"`app/<feature>.go` imports only that feature's subfolders.",
	},
	ruleFeatureLayout: {
		"unexpected folder or Go file in a feature",
		"A feature holds README.md, constants.go, errors.go, files declaring its data types, and the folders service/ (optionally split into service/<name>/ subpackages, one level deep), storage/, transport/, integration/<system>/, internal/, tests/, and testdata/. Every feature has service/. Make a sub-feature a sibling feature.",
		"Features",
		"The feature folder itself holds only these folders, the README, `constants.go`, `errors.go`, and the files declaring the data types its layers share.",
	},
	ruleFeatureName: {
		"feature folder name is not lowercase letters",
		"Name the folder with lowercase letters only, singular, matching its package name.",
		"Features",
		"Name a feature folder with lowercase letters, singular.",
	},
	ruleFeatureReadme: {
		"feature README is missing",
		"Add README.md describing what the feature owns, where it keeps data, its routes, and what it depends on.",
		"Features",
		"What the feature owns, where it keeps data, its routes, and what it depends on.",
	},
	ruleFeatureTests: {
		"feature has no tests",
		"Add tests in features/<name>/tests/ (package tests).",
		"Tests and coverage",
		"A feature's tests live in `tests/` and test it through its exported API.",
	},
	ruleTestPlacement: {
		"test file outside tests/",
		"A feature's tests live in features/<name>/tests/, and that folder holds only _test.go files.",
		"Features",
		"Every test for the feature, as package `tests`. Only `_test.go` files.",
	},
	ruleServiceIO: {
		"disk access in business logic",
		"Move file and database access out of service/ into the feature's storage/.",
		"Features",
		"Keep disk access out of `service/`; it goes in `storage/`.",
	},
	ruleEnvAccess: {
		"environment read outside core/config",
		"Read environment variables in core/config and pass values in through the feature's Config.",
		"Features",
		"Keep features free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	ruleProcessExit: {
		"process exit outside cmd/",
		"Return an error; only cmd/ may exit the process.",
		"Features",
		"Keep features free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	ruleInitFunc: {
		"init() function",
		"Register explicitly from the wiring instead.",
		"Features",
		"Keep features free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	rulePackageState: {
		"mutable package-level variable",
		"Keep state on a struct the service owns. Allowed: sentinel errors, var _ checks, regexp.MustCompile, and //go:embed.",
		"Features",
		"Keep features free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`.",
	},
	ruleConstPlacement: {
		"constant declared outside the feature's constants.go",
		"Declare every constant of the feature in constants.go at the top of the feature folder. A feature whose service/ is split into subpackages may instead declare them in the constants.go of the service/ or integration/<system>/ package that uses them. constants.go holds only constants.",
		"Features",
		"Every constant of the feature, from any layer, such as its route and theme names.",
	},
	ruleErrorPlacement: {
		"sentinel error declared outside the feature's errors.go",
		"Declare every sentinel error of the feature (Err... variables) in errors.go at the top of the feature folder. A feature whose service/ is split into subpackages may instead declare them in the errors.go of the service/ or integration/<system>/ package that returns them. errors.go holds only sentinel errors.",
		"Features",
		"Every sentinel error of the feature (`Err...`), from any layer.",
	},
	ruleTypeFile: {
		"a method is not in the file of its type",
		"Declare every method in the same file as its type. Group files by topic, not one file per type: Settings and its values such as Theme share settings.go. Test files are exempt.",
		"Features",
		"Every method is in the same file as its type.",
	},
	ruleTypesFirst: {
		"type declared after a function",
		"Declare every type at the top of the file, before the first function: the main type first, then the interfaces and small types it uses. Constructors and methods follow. Test files are exempt.",
		"Features",
		"Every type, before the first function: the main struct first, then the interfaces and small types it uses.",
	},
	ruleServiceEntry: {
		"service/service.go does not declare Service and New",
		"Every feature's service/service.go declares the Service struct, the interfaces it needs, and New, which returns the Service. It is where a reader starts. When service/ is split into subpackages, the README names each package's entry point instead, and any service.go still declares Service and New.",
		"Features",
		"Every feature has `service/service.go` with the `Service` struct, the interfaces it needs, and `New`",
	},
	ruleDocComment: {
		"function or type without a doc comment",
		"Write a comment directly above every function, method, and type that says what it is or does, starting with its name: \"// Get returns the user's settings.\" Test files are exempt.",
		"Features",
		"Every function, method, and type has a doc comment directly above it that says what it is or does, starting with its name",
	},
	ruleFileName: {
		"file name is not lowercase snake_case",
		"Name Go files in lowercase snake_case, such as project_access.go.",
		"Features",
		"Name Go files in lowercase snake_case, after what they do",
	},
	ruleBannedName: {
		"generic file or folder name",
		"Name files and folders after what they do, not util, helper, common, misc, shared, base, model(s), port(s), or services. Put types in the file for their topic and declare an interface next to the code that uses it.",
		"Features",
		"`util`, `helper`, `common`, `misc`, `shared`, `base`, `model(s)`, `port(s)`, and `services` are not allowed.",
	},
	rulePackageName: {
		"package name does not match its folder",
		"Use the folder name as the package name. A feature's tests/ folder is package tests.",
		"Features",
		"A package is named after its folder; a feature's `tests/` folder is package `tests`.",
	},
	ruleCoreLayout: {
		"unknown core area",
		"core/ contains only access/, audit/, config/, events/, lxd/, output/, storage/, transport/, and version/.",
		"Core",
		"`internal/core/` holds the mechanisms features share and the event streams they publish to each other, never a feature's rules.",
	},
	ruleLegacyFreeze: {
		"Go file in a legacy folder",
		"Put new backend code in internal/features/<name>/ or internal/core/. Legacy folders only shrink as features move out.",
		"Where code goes",
		"Those folders are frozen: no new Go files go there, and each migration moves files out",
	},
}

var coreAreas = map[string]bool{"access": true, "audit": true, "config": true, "events": true, "lxd": true, "output": true, "storage": true, "transport": true, "version": true}

var bannedNames = map[string]bool{
	"util": true, "utils": true, "helper": true, "helpers": true, "common": true,
	"misc": true, "shared": true, "base": true, "model": true, "models": true,
	"port": true, "ports": true, "services": true,
}

// legacyWiring are the composition packages that predate internal/app. They
// may import a feature's transport/ and integration/ until internal/app
// replaces them; no wiring imports storage/.
var legacyWiring = map[string]bool{
	"internal/service": true,
}
