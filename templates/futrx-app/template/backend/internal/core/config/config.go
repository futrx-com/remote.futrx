// Package config is the only place that reads app.json and the environment.
package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var kept = []string{"PATH", "HOME", "TMPDIR", "LANG", "TZ", "PORT", "APP_ROOT", "APP_DATA"}

// Config is everything the app knows about itself and where its files are.
type Config struct {
	Name           string   `json:"name"`
	Slug           string   `json:"slug"`
	Port           int      `json:"port"`
	Host           string   `json:"host"` // The Remote this app runs on.
	TimeZone       string   `json:"timeZone"`
	FrameAncestors []string `json:"frameAncestors"`
	Secrets        []string `json:"secrets"` // Names of the project secrets this app may use.

	Root     string `json:"-"`
	DataPath string `json:"-"` // Everything the app saves. Never in version history.
	DistPath string `json:"-"` // The built screens.
	Preview  bool   `json:"-"` // A temporary copy with sample data.
	Watcher  string `json:"-"` // Where systemd wants to hear that the app works.

	secrets map[string]string
}

// Load reads app.json from APP_ROOT, or from the folder the app was started in.
func Load() (Config, error) {
	root := os.Getenv("APP_ROOT")
	if root == "" {
		var err error
		if root, err = os.Getwd(); err != nil {
			return Config{}, err
		}
	}
	text, err := os.ReadFile(filepath.Join(root, "app.json"))
	if err != nil {
		return Config{}, fmt.Errorf("the app has to be started from its own folder: %w", err)
	}
	config := Config{TimeZone: "UTC"}
	if err := json.Unmarshal(text, &config); err != nil {
		return Config{}, fmt.Errorf("app.json: %w", err)
	}
	config.Root = root
	config.DistPath = filepath.Join(root, "frontend", "dist")
	config.DataPath = filepath.Join(root, ".data")
	config.Watcher = os.Getenv("NOTIFY_SOCKET")
	config.Preview = os.Getenv("APP_PREVIEW") == "1"
	if path := os.Getenv("APP_DATA"); path != "" {
		config.DataPath = path
	}
	config.takeSecrets()
	if port := os.Getenv("PORT"); port != "" {
		if config.Port, err = strconv.Atoi(port); err != nil {
			return Config{}, fmt.Errorf("PORT: %w", err)
		}
	}
	if err := os.MkdirAll(config.DataPath, 0o700); err != nil {
		return Config{}, err
	}
	return config, nil
}

// Keeps the secrets this app names, and forgets everything else the system handed over.
func (c *Config) takeSecrets() {
	c.secrets = map[string]string{}
	for _, name := range c.Secrets {
		if value := os.Getenv(name); value != "" {
			c.secrets[name] = value
		} else {
			slog.Warn("a secret is missing. Add it in Remote under Containers, Secrets, and run ./app restart", "name", name)
		}
	}
	for _, pair := range os.Environ() {
		if name, _, _ := strings.Cut(pair, "="); len(c.Secrets) > 0 && !slices.Contains(kept, name) {
			os.Unsetenv(name)
		}
	}
}

// Secret gives the value of a project secret named in app.json. It says false if nobody has added it yet.
func (c Config) Secret(name string) (string, bool) {
	value, found := c.secrets[name]
	return value, found
}

// Data gives the path of a file or folder inside the data folder.
func (c Config) Data(parts ...string) string {
	return filepath.Join(append([]string{c.DataPath}, parts...)...)
}
