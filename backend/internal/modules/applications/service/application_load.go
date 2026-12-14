package service

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// LoadApplication loads and validates applications/<id> in catalog the way
// the catalog loads a built-in application, under the strict manifest
// decoder. The package store runs every new upload through it before
// publishing it, so an upload is judged by the loader itself rather than by a
// parallel set of checks that could drift from it.
func LoadApplication(catalog fs.FS, id string) (Application, error) {
	application, _, err := loadApplication(catalog, id)
	return application, err
}

// loadApplication loads applications/<id> in catalog under the strict
// manifest decoder, returning the application and its install script.
func loadApplication(catalog fs.FS, id string) (Application, []byte, error) {
	return loadApplicationManifest(catalog, id, false)
}

// loadPersistedApplication preserves the decoder behavior that was in force
// when an older uploaded package was accepted. Recognized values still pass
// all current semantic validation and every derived field is recomputed below.
func loadPersistedApplication(catalog fs.FS, id string) (Application, []byte, error) {
	return loadApplicationManifest(catalog, id, true)
}

// loadApplicationManifest loads and validates applications/<id> in catalog:
// its manifest, the capabilities derived from its directories, and its
// install script. legacyJSONCompatibility selects the decoder stored uploads
// were accepted under.
func loadApplicationManifest(
	catalog fs.FS,
	id string,
	legacyJSONCompatibility bool,
) (Application, []byte, error) {
	root := path.Join(applications.CatalogDir, id)
	readManifest := ReadApplicationManifest
	if legacyJSONCompatibility {
		readManifest = readPersistedApplicationManifest
	}
	raw, err := readManifest(catalog, path.Join(root, "application.json"))
	if err != nil {
		return Application{}, nil, fmt.Errorf("read application.json: %w", err)
	}
	var application Application
	if legacyJSONCompatibility {
		err = decodePersistedApplicationManifest(raw, &application)
	} else {
		err = decodeApplicationManifest(raw, &application)
	}
	if err != nil {
		return Application{}, nil, fmt.Errorf("parse application.json: %w", err)
	}
	if application.ID == "" {
		application.ID = id
	}
	if application.ID != id {
		return Application{}, nil, fmt.Errorf("application id %q does not match directory %q", application.ID, id)
	}
	if !applications.ValidApplicationID(application.ID) {
		return Application{}, nil, fmt.Errorf(
			"application id %q must be lowercase letters, digits and dashes, starting with a letter or digit",
			application.ID,
		)
	}
	if err := resolveEnvironmentDefaults(catalog, root, application.Env); err != nil {
		return Application{}, nil, err
	}
	// Container metadata is derived from the package below. A manifest
	// cannot claim a build identity or commands that the package does not carry.
	application.Container = nil
	if err := validateInfraScriptPath(application.Preinstall, "preinstall"); err != nil {
		return Application{}, nil, err
	}
	var preinstall []byte
	if application.Preinstall != "" {
		if preinstall, err = fs.ReadFile(catalog, path.Join(root, application.Preinstall)); err != nil {
			return Application{}, nil, fmt.Errorf("read preinstall script %q: %w", application.Preinstall, err)
		}
	}
	if err := validateInfraScriptPath(application.Install, "install"); err != nil {
		return Application{}, nil, err
	}
	if err := validateInfraScriptPath(application.Uninstall, "uninstall"); err != nil {
		return Application{}, nil, err
	}
	if application.Uninstall != "" {
		if _, err := fs.ReadFile(catalog, path.Join(root, application.Uninstall)); err != nil {
			return Application{}, nil, fmt.Errorf("read uninstall script %q: %w", application.Uninstall, err)
		}
	}
	ui, err := loadApplicationUI(catalog, path.Join(root, "ui"), application.UI)
	if err != nil {
		return Application{}, nil, fmt.Errorf("ui: %w", err)
	}
	application.UI = ui

	programs, err := loadPrograms(catalog, root)
	if err != nil {
		return Application{}, nil, fmt.Errorf("precompiled programs: %w", err)
	}
	application.hostBinary = programs.host
	backend, err := loadApplicationBackend(catalog, path.Join(root, applications.BackendDir), application.Backend, programs.host != nil)
	if err != nil {
		return Application{}, nil, fmt.Errorf("backend: %w", err)
	}
	application.Backend = backend

	skills, err := loadApplicationSkills(catalog, path.Join(root, applications.SkillsDir))
	if err != nil {
		return Application{}, nil, fmt.Errorf("skills: %w", err)
	}
	application.Skills = skills

	infrastructure, err := loadApplicationInfrastructure(
		catalog, root, application.ID, application.Version, application.Install, preinstall, programs.commands)
	if err != nil {
		return Application{}, nil, err
	}
	application.Install = infrastructure.installPath
	application.Container = infrastructure.container
	if err := validateApplication(application); err != nil {
		return Application{}, nil, err
	}
	return application, infrastructure.script, nil
}

// resolveEnvironmentDefaults replaces each defaultFile with the contents of
// that file under the application's infra/ directory.
func resolveEnvironmentDefaults(catalog fs.FS, root string, variables []EnvVar) error {
	for index := range variables {
		variable := &variables[index]
		if variable.DefaultFile == "" {
			continue
		}
		if variable.Default != "" || !fs.ValidPath(variable.DefaultFile) ||
			!strings.HasPrefix(variable.DefaultFile, "infra/") {
			return fmt.Errorf("env %q has an invalid defaultFile", variable.Key)
		}
		contents, err := fs.ReadFile(catalog, path.Join(root, variable.DefaultFile))
		if err != nil {
			return fmt.Errorf("env %q defaultFile: %w", variable.Key, err)
		}
		if len(contents) > 128<<10 {
			return fmt.Errorf("env %q defaultFile exceeds 128 KiB", variable.Key)
		}
		if !utf8.Valid(contents) {
			return fmt.Errorf("env %q defaultFile is not UTF-8", variable.Key)
		}
		variable.Default = string(contents)
		variable.DefaultFile = ""
	}
	return nil
}
