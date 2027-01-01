package config_test

import (
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/core/config"
)

func TestLoadServerDefaults(t *testing.T) {
	for _, key := range []string{"HOST", "PORT", "DATA_DIR", "INSTALL_DIR", "BASE_URL", "AGENT_CAPABILITY_TIMEOUT",
		"SETUP_TOKEN_TTL", "AUDIT_RETENTION_MONTHS", "FUTRX_LAUNCH_TIMEOUT", "VAULT_KEY_FILE"} {
		t.Setenv(key, "")
	}
	want := config.Server{
		Host:                   "127.0.0.1",
		Port:                   "7682",
		DataDir:                "/opt/remote.futrx/data",
		InstallDir:             "/opt/remote.futrx",
		VaultKeyFile:           "/etc/remote.futrx/vault.key",
		AgentCapabilityTimeout: 30 * time.Second,
		SetupTokenTTL:          30 * time.Minute,
		AuditRetentionMonths:   audit.DefaultRetentionMonths,
	}
	if got := config.LoadServer(); got != want {
		t.Fatalf("LoadServer() = %+v, want %+v", got, want)
	}
	if got := want.Addr(); got != "127.0.0.1:7682" {
		t.Fatalf("Addr() = %q", got)
	}
}

func TestLoadServerReadsDurationsAndKeepsAnExplicitZero(t *testing.T) {
	t.Setenv("AGENT_CAPABILITY_TIMEOUT", "42s")
	t.Setenv("SETUP_TOKEN_TTL", "45m")
	t.Setenv("FUTRX_LAUNCH_TIMEOUT", "2m")
	server := config.LoadServer()
	if server.AgentCapabilityTimeout != 42*time.Second || server.SetupTokenTTL != 45*time.Minute ||
		server.ContainerLaunchTimeout != 2*time.Minute {
		t.Fatalf("durations = %+v", server)
	}

	t.Setenv("AGENT_CAPABILITY_TIMEOUT", "0")
	if got := config.LoadServer().AgentCapabilityTimeout; got != 0 {
		t.Fatalf("explicit zero capability timeout = %s, want 0", got)
	}
}

func TestLoadServerFallsBackOnInvalidValues(t *testing.T) {
	t.Setenv("AGENT_CAPABILITY_TIMEOUT", "invalid")
	t.Setenv("SETUP_TOKEN_TTL", "-5m")
	t.Setenv("AUDIT_RETENTION_MONTHS", "many")
	server := config.LoadServer()
	if server.AgentCapabilityTimeout != 30*time.Second || server.SetupTokenTTL != 30*time.Minute ||
		server.AuditRetentionMonths != audit.DefaultRetentionMonths {
		t.Fatalf("fallbacks = %+v", server)
	}
}

func TestPublicHostnameUsesInstalledDomain(t *testing.T) {
	got, err := config.PublicHostname("https://remote.example.com:8443/path")
	if err != nil || got != "remote.example.com" {
		t.Fatalf("PublicHostname = %q, %v", got, err)
	}
	if _, err := config.PublicHostname("remote.example.com"); err == nil {
		t.Fatal("PublicHostname accepted a URL without a scheme")
	}
}
