package config

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
)

// Server is what the server's environment configures: where it listens and
// keeps its files, its public address, and the limits an operator may change.
// Fixed policy, such as how long a capability catalog is cached, belongs to
// the module that applies it, not here.
type Server struct {
	// Host is $HOST, the address the server listens on (default 127.0.0.1).
	Host string
	// Port is $PORT, the port the server listens on (default 7682).
	Port string
	// DataDir is $DATA_DIR, where the server keeps its files
	// (default /opt/remote.futrx/data).
	DataDir string
	// AppSnapshotSHA256 selects an operator-staged marketplace snapshot.
	AppSnapshotSHA256 string
	// AppMarketplaceURL opts into the signed binary distribution feed.
	AppMarketplaceURL string
	// InstallDir is $INSTALL_DIR, where Remote is installed
	// (default /opt/remote.futrx).
	InstallDir string
	// BaseURL is $BASE_URL, the public address chosen at installation.
	BaseURL string
	// AgentCapabilityTimeout is $AGENT_CAPABILITY_TIMEOUT, a Go duration that
	// bounds one provider's whole model and capability probe (default 30s;
	// "0" disables the limit).
	AgentCapabilityTimeout time.Duration
	// SetupTokenTTL is $SETUP_TOKEN_TTL, a Go duration: how long a printed
	// first-boot setup token stays usable (default 30m).
	SetupTokenTTL time.Duration
	// AuditRetentionMonths is $AUDIT_RETENTION_MONTHS: how many monthly audit
	// files to keep, including the current one (default
	// audit.DefaultRetentionMonths). Below 1, every file is kept.
	AuditRetentionMonths int
	// ApplicationGoTool is $REMOTE_APPLICATION_GO, the Go toolchain that builds
	// installed applications' backends, or empty to find one.
	ApplicationGoTool string
	// ContainerLaunchTimeout is $FUTRX_LAUNCH_TIMEOUT, a Go duration that
	// bounds launching a project container (default 0, no limit).
	ContainerLaunchTimeout time.Duration
}

// LoadServer reads Server from the server's environment. An unset or invalid
// value takes its default.
func LoadServer() Server {
	return Server{
		Host:                   envString("HOST", "127.0.0.1"),
		Port:                   envString("PORT", "7682"),
		AppMarketplaceURL:      envString("REMOTE_APP_MARKETPLACE_URL", ""),
		AppSnapshotSHA256:      envString("REMOTE_APP_SNAPSHOT_SHA256", ""),
		DataDir:                envString("DATA_DIR", "/opt/remote.futrx/data"),
		InstallDir:             envString("INSTALL_DIR", "/opt/remote.futrx"),
		BaseURL:                envString("BASE_URL", ""),
		AgentCapabilityTimeout: envDuration("AGENT_CAPABILITY_TIMEOUT", 30*time.Second),
		SetupTokenTTL:          envDuration("SETUP_TOKEN_TTL", 30*time.Minute),
		AuditRetentionMonths:   envInt("AUDIT_RETENTION_MONTHS", audit.DefaultRetentionMonths),
		ApplicationGoTool:      envString("REMOTE_APPLICATION_GO", ""),
		ContainerLaunchTimeout: envDuration("FUTRX_LAUNCH_TIMEOUT", 0),
	}
}

// Addr is the address the server listens on, host:port.
func (s Server) Addr() string {
	return s.Host + ":" + s.Port
}

// PublicHostname returns the hostname of baseURL, the public address chosen
// at installation, or an error unless it is an absolute URL.
func PublicHostname(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" {
		return "", errors.New("BASE_URL must be an absolute URL")
	}
	return parsed.Hostname(), nil
}

// envString returns the variable key, or def when it is unset or empty.
func envString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// envDuration parses a Go duration from the variable key. An unset, invalid,
// or negative value falls back to def; an explicit "0" is kept.
func envDuration(key string, def time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return def
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil || parsed < 0 {
		return def
	}
	return parsed
}

// envInt parses a non-negative integer from the variable key, falling back
// to def when it is unset, invalid, or negative.
func envInt(key string, def int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return def
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < 0 {
		return def
	}
	return parsed
}
