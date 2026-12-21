package main

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
	"text/template"
)

// templateValues are the installation settings the host configuration
// templates may reference. A template that names anything else fails to
// render instead of producing a silently broken file.
type templateValues struct {
	// Hostname is the public hostname, such as remote.example.com.
	Hostname string
	// HostnameRegexp is Hostname with its dots escaped for Caddy regexps.
	HostnameRegexp string
	// InstallDir is the installed checkout, such as /opt/remote.futrx.
	InstallDir string
	// ServicePort is the backend's loopback port.
	ServicePort string
	// LocalHTTPS limits HTTPS to the host and its project containers.
	LocalHTTPS bool
	// Bridge is the LXD bridge, such as lxdbr0.
	Bridge string
	// BridgeIP is the bridge's IPv4 address without its prefix length.
	BridgeIP string
	// HostCLIBinDir holds the host agent CLIs Remote manages.
	HostCLIBinDir string
}

// templateFiles are the host configuration files the installer renders.
//
//go:embed templates/*.tmpl
var templateFiles embed.FS

// renderTemplate renders templates/<name>.tmpl with values.
func renderTemplate(name string, values templateValues) ([]byte, error) {
	parsed, err := template.New(name+".tmpl").Option("missingkey=error").ParseFS(templateFiles, "templates/"+name+".tmpl")
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var out bytes.Buffer
	if err := parsed.Execute(&out, values); err != nil {
		return nil, fmt.Errorf("render template %s: %w", name, err)
	}
	return out.Bytes(), nil
}

// hostnameRegexp escapes the dots in a hostname so a Caddy regexp matches
// them literally. Hostnames are validated to DNS characters before this runs.
func hostnameRegexp(hostname string) string {
	return strings.ReplaceAll(hostname, ".", `\.`)
}
