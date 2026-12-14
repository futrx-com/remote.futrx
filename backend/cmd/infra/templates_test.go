package main

import (
	"strings"
	"testing"
)

// testValues are complete template values for rendering tests.
var testValues = templateValues{
	Hostname:       "remote.example.com",
	HostnameRegexp: hostnameRegexp("remote.example.com"),
	InstallDir:     "/opt/remote.futrx",
	ServicePort:    "7682",
	Bridge:         "lxdbr0",
	BridgeIP:       "10.1.2.1",
	HostCLIBinDir:  "/opt/remote.futrx/data/host-clis/bin",
}

func TestEveryTemplateRendersWithoutPlaceholders(t *testing.T) {
	entries, err := templateFiles.ReadDir("templates")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 7 {
		t.Fatalf("expected 7 templates, found %d", len(entries))
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".tmpl")
		out, err := renderTemplate(name, testValues)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(string(out), "{{") {
			t.Errorf("%s still contains a template action", name)
		}
	}
}

func TestCaddyfileSiteBlocksUseOnDemandTLS(t *testing.T) {
	out, err := renderTemplate("Caddyfile", testValues)
	if err != nil {
		t.Fatal(err)
	}
	caddyfile := string(out)
	if block := siteBlock(caddyfile, "code.remote.example.com"); block != "" {
		t.Fatal("removed shared code hostname block is still present")
	}
	for _, site := range []string{"*.remote.example.com", "*.dev.remote.example.com"} {
		block := siteBlock(caddyfile, site)
		if block == "" {
			t.Fatalf("%s block is missing", site)
		}
		if !strings.Contains(block, "tls {") {
			t.Errorf("%s is not assigned an explicit TLS policy", site)
		}
		if !strings.Contains(block, "on_demand") {
			t.Errorf("%s does not use the on-demand TLS policy", site)
		}
	}
	if !strings.Contains(caddyfile, `--[a-z0-9-]+\.remote\.example\.com\.?`) {
		t.Error("named application origin regexp does not escape the hostname")
	}
	if !strings.Contains(caddyfile, "reverse_proxy {re.host.1}.lxd:{re.host.2}") {
		t.Error("Caddy placeholders were not preserved")
	}
}

func TestServiceUnitCarriesInstallSettings(t *testing.T) {
	out, err := renderTemplate("remote.futrx.service", testValues)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"ExecStart=/opt/remote.futrx/backend/remote",
		"Environment=PORT=7682",
		"Environment=BASE_URL=https://remote.example.com",
		"Environment=PATH=/opt/remote.futrx/data/host-clis/bin:/usr/local/sbin:",
	} {
		if !strings.Contains(string(out), line) {
			t.Errorf("unit is missing %q", line)
		}
	}
}

func TestBootUnitsRunTheInfraBinary(t *testing.T) {
	for name, want := range map[string]string{
		"futrx-lxd-forward.service": "ExecStart=/opt/remote.futrx/backend/remote-infra forward-containers --bridge=lxdbr0",
		"lxc-ipv4-heal.service":     "ExecStart=/opt/remote.futrx/backend/remote-infra heal-container-ipv4",
	} {
		out, err := renderTemplate(name, testValues)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), want) {
			t.Errorf("%s: missing %q", name, want)
		}
	}
}

func TestIPv4HealKeepsTheShellSyslogIdentifier(t *testing.T) {
	out, err := renderTemplate("lxc-ipv4-heal.service", testValues)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "\nSyslogIdentifier=lxc-ipv4-heal\n") {
		t.Fatalf("journalctl -t lxc-ipv4-heal would find nothing:\n%s", out)
	}
}

func TestUnknownTemplateValueFails(t *testing.T) {
	if _, err := renderTemplate("missing", testValues); err == nil {
		t.Fatal("rendering a missing template succeeded")
	}
}

// siteBlock returns the brace-balanced Caddy site block that opens with
// "<site> {", or "" when there is none.
func siteBlock(caddyfile, site string) string {
	var block strings.Builder
	depth := 0
	inside := false
	for _, line := range strings.Split(caddyfile, "\n") {
		if !inside && line == site+" {" {
			inside = true
		}
		if !inside {
			continue
		}
		block.WriteString(line + "\n")
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth == 0 {
			return block.String()
		}
	}
	return ""
}

func TestLoginShellsGetTheManagedHostCLIPath(t *testing.T) {
	out, err := renderTemplate("remote-futrx-host-clis.sh", testValues)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `export PATH="/opt/remote.futrx/data/host-clis/bin${PATH:+:$PATH}"`) {
		t.Fatalf("login shells do not receive the managed host CLI path:\n%s", out)
	}
}
