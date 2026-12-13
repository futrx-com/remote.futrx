package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// svcSettingsApplication is a UI application with one structured, required
// install input that has a default.
func svcSettingsApplication() service.Application {
	return service.Application{
		ID: "settings", Name: "Settings", Scopes: []applications.Scope{applications.ScopeGlobal},
		UI: &service.ApplicationUI{},
		Env: []service.EnvVar{{
			Key: "SETTINGS_JSON", Format: "json", Required: true,
			Default: `{"editor.fontSize": 14}`,
		}},
	}
}

func TestResolveEnvValidatesCompleteJSONSettingsBeforeInstall(t *testing.T) {
	application := svcSettingsApplication()
	ctx := context.Background()
	for _, provided := range []string{`{"editor.fontSize":`, `[]`, `null`, `"text"`} {
		store := &svcFakeStore{}
		s := service.New(&svcSingleRegistry{application: application}, store, nil, nil, nil)
		_, err := s.Install(ctx, service.InstallRequest{
			ApplicationID: application.ID, Scope: applications.ScopeGlobal,
			Env: map[string]string{"SETTINGS_JSON": provided},
		})
		if !errors.Is(err, applications.ErrInvalidEnv) {
			t.Errorf("value %q: error = %v, want ErrInvalidEnv", provided, err)
		}
		if store.putCount() != 0 {
			t.Errorf("value %q: an invalid setting was persisted", provided)
		}
	}

	chosen := `{"editor.fontSize": 18, "files.autoSave": "off"}`
	for provided, want := range map[string]string{chosen: chosen, "": application.Env[0].Default} {
		store := &svcFakeStore{}
		s := service.New(&svcSingleRegistry{application: application}, store, nil, nil, nil)
		env := map[string]string{}
		if provided != "" {
			env["SETTINGS_JSON"] = provided
		}
		view, err := s.Install(ctx, service.InstallRequest{ApplicationID: application.ID, Scope: applications.ScopeGlobal, Env: env})
		if err != nil {
			t.Fatalf("install with %q: %v", provided, err)
		}
		if got := store.lastPut(t).Env["SETTINGS_JSON"]; got != want {
			t.Fatalf("stored settings = %q, want %q", got, want)
		}
		if view.EnvPublic["SETTINGS_JSON"] != want {
			t.Fatalf("reported settings = %+v, want %q", view.EnvPublic, want)
		}
	}
}

func TestValidateEnvValueChecksOnlyStructuredInputs(t *testing.T) {
	structured := service.EnvVar{Key: "CONFIG", Format: "json"}
	for value, wantErr := range map[string]bool{
		"":        false,
		`{}`:      false,
		`{"a":1}`: false,
		`[1]`:     true,
		`null`:    true,
		`{`:       true,
		`{"big":"` + strings.Repeat("x", 128<<10) + `"}`: true,
	} {
		err := service.ValidateEnvValue(structured, value)
		if (err != nil) != wantErr || (err != nil && !errors.Is(err, applications.ErrInvalidEnv)) {
			t.Errorf("ValidateEnvValue(%.20q) = %v, want error %v", value, err, wantErr)
		}
	}
	if err := service.ValidateEnvValue(service.EnvVar{Key: "TEXT"}, "{"); err != nil {
		t.Fatalf("free text was validated as JSON: %v", err)
	}
}

// Blank inputs take their default, a password generator fills a blank secret,
// and a required input with neither is refused before anything is recorded.
func TestInstallResolvesDefaultsGeneratedSecretsAndRequiredInputs(t *testing.T) {
	application := service.Application{
		ID: "db", Name: "Database", Scopes: []applications.Scope{applications.ScopeGlobal}, UI: &service.ApplicationUI{},
		Env: []service.EnvVar{
			{Key: "USER", Default: "postgres"},
			{Key: "PASSWORD", Secret: true, Generate: "password"},
			{Key: "OPTIONAL"},
			{Key: "TOKEN", Required: true},
		},
		Connection: service.Connection{UserEnv: "USER", PasswordEnv: "PASSWORD", DatabaseEnv: "OPTIONAL"},
	}
	store := &svcFakeStore{}
	s := service.New(&svcSingleRegistry{application: application}, store, nil, nil, nil)
	ctx := context.Background()

	if _, err := s.Install(ctx, service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}); !errors.Is(err, applications.ErrRequiredEnv) {
		t.Fatalf("missing required input = %v, want ErrRequiredEnv", err)
	}
	view, err := s.Install(ctx, service.InstallRequest{
		ApplicationID: "db", Scope: applications.ScopeGlobal,
		Env: map[string]string{"TOKEN": "  abc  ", "USER": "   "},
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	stored := store.lastPut(t).Env
	if stored["USER"] != "postgres" || stored["TOKEN"] != "abc" {
		t.Fatalf("stored env = %v", stored)
	}
	if _, present := stored["OPTIONAL"]; present {
		t.Fatalf("a blank optional input was stored: %v", stored)
	}
	password := stored["PASSWORD"]
	if len(password) != 24 || strings.Trim(password, applications.PasswordAlphabet) != "" {
		t.Fatalf("generated password %q is not 24 characters of the alphabet", password)
	}
	if _, leaked := view.EnvPublic["PASSWORD"]; leaked || view.Env != nil {
		t.Fatalf("view leaked the secret: %+v", view)
	}
	credentials, err := s.Credentials(ctx, view.ID)
	if err != nil {
		t.Fatal(err)
	}
	if credentials.Username != "postgres" || credentials.Password != password || credentials.Database != "" {
		t.Fatalf("credentials = %+v", credentials)
	}
}
