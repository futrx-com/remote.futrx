package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/core/config"
)

// Whatever the system hands over is forgotten, also when the app names no secrets.
func TestInheritedEnvironmentIsForgotten(t *testing.T) {
	before := os.Environ()
	t.Cleanup(func() {
		for _, pair := range before {
			name, value, _ := strings.Cut(pair, "=")
			os.Setenv(name, value)
		}
	})
	for name, secrets := range map[string]string{"no secrets": `[]`, "one secret": `["WANTED"]`} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("APP_ROOT", root)
			t.Setenv("APP_DATA", filepath.Join(root, "data"))
			t.Setenv("PORT", "8123")
			t.Setenv("WANTED", "value")
			t.Setenv("SOMEONE_ELSES_TOKEN", "value")
			if err := os.WriteFile(filepath.Join(root, "app.json"), []byte(`{"secrets":`+secrets+`}`), 0o600); err != nil {
				t.Fatal(err)
			}
			loaded, err := config.Load()
			if err != nil {
				t.Fatal(err)
			}
			for _, gone := range []string{"WANTED", "SOMEONE_ELSES_TOKEN"} {
				if _, found := os.LookupEnv(gone); found {
					t.Errorf("%s is still in the environment", gone)
				}
			}
			if os.Getenv("APP_ROOT") != root || os.Getenv("PATH") == "" || loaded.Port != 8123 {
				t.Error("the app's own variables are gone")
			}
			if _, found := loaded.Secret("WANTED"); found != (secrets != "[]") {
				t.Error("a named secret is readable exactly when app.json names it")
			}
		})
	}
}
