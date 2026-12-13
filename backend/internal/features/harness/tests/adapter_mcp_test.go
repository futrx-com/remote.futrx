package tests

import (
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// adapterSampleMCPServers is one valid server of each transport, each with a
// secret passed by variable name.
func adapterSampleMCPServers() adapter.MCPServers {
	return adapter.MCPServers{
		{
			Name: "github", Transport: adapter.MCPStdio, Command: "npx", Args: []string{"-y", "@acme/github-mcp"},
			Env: []adapter.MCPSetting{{Name: "GITHUB_TOKEN", FromEnv: "REMOTE_MCP_GITHUB_TOKEN"}, {Name: "LOG_LEVEL", Value: "warn"}},
		},
		{
			Name: "docs", Transport: adapter.MCPHTTP, URL: "https://docs.acme.example/mcp",
			Headers: []adapter.MCPSetting{{Name: "Authorization", FromEnv: "REMOTE_MCP_DOCS_AUTH"}},
		},
	}
}

// TestAdapterMCPServersValidateAcceptsSupportedServers checks valid servers and the
// variables their secrets arrive in.
func TestAdapterMCPServersValidateAcceptsSupportedServers(t *testing.T) {
	servers := adapterSampleMCPServers()
	if err := servers.Validate([]adapter.MCPTransport{adapter.MCPStdio, adapter.MCPHTTP}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	// The secrets' variables are exactly the settings' FromEnv names, of
	// both stdio Env and HTTP Headers: LaunchSpec.Validate reserves them for
	// a run with these servers, and only them.
	manifest, run := adapterDeviceCodeManifest(), adapter.Run{MCPServers: servers}
	for _, name := range []string{"REMOTE_MCP_GITHUB_TOKEN", "REMOTE_MCP_DOCS_AUTH"} {
		err := adapter.LaunchSpec{Env: []string{name + "=x"}}.Validate(manifest, run)
		if !errors.Is(err, adapter.ErrInvalidManifest) || !strings.Contains(err.Error(), "may not set "+name) {
			t.Errorf("Env %s with the servers: Validate() = %v, want it reserved", name, err)
		}
		if err := (adapter.LaunchSpec{Env: []string{name + "=x"}}).Validate(manifest, adapter.Run{}); err != nil {
			t.Errorf("Env %s without the servers: Validate() = %v, want nil", name, err)
		}
	}
	for _, name := range []string{"GITHUB_TOKEN", "LOG_LEVEL", "warn"} {
		if err := (adapter.LaunchSpec{Env: []string{name + "=x"}}).Validate(manifest, run); err != nil {
			t.Errorf("Env %s: Validate() = %v; only FromEnv variables are reserved", name, err)
		}
	}
	if err := (adapter.MCPServers{}).Validate(nil); err != nil {
		t.Fatalf("Validate() with no servers = %v", err)
	}
}

// TestAdapterMCPServersValidateReportsEveryProblem checks each rule.
func TestAdapterMCPServersValidateReportsEveryProblem(t *testing.T) {
	cases := map[string]struct {
		edit func(*adapter.MCPServers)
		want string
	}{
		"unsupported transport": {func(s *adapter.MCPServers) { *s = (*s)[1:] }, "does not support http servers"},
		"repeated name":         {func(s *adapter.MCPServers) { (*s)[1].Name = "github" }, `"github" is listed twice`},
		"bad name":              {func(s *adapter.MCPServers) { (*s)[0].Name = "git hub" }, "must be letters, digits"},
		"unknown transport":     {func(s *adapter.MCPServers) { (*s)[0].Transport = "grpc" }, `unknown transport "grpc"`},
		"no command":            {func(s *adapter.MCPServers) { (*s)[0].Command = " " }, "needs a Command"},
		"stdio with url":        {func(s *adapter.MCPServers) { (*s)[0].URL = "https://x.example" }, "has no URL or Headers"},
		"relative url":          {func(s *adapter.MCPServers) { (*s)[1].URL = "/mcp" }, "absolute HTTP or HTTPS URL"},
		"http with command":     {func(s *adapter.MCPServers) { (*s)[1].Command = "npx" }, "has no Command, Args, or Env"},
		"value and secret":      {func(s *adapter.MCPServers) { (*s)[0].Env[1].FromEnv = "LEVEL_SECRET" }, "exactly one of Value and FromEnv"},
		"neither":               {func(s *adapter.MCPServers) { (*s)[0].Env[1].Value = "" }, "exactly one of Value and FromEnv"},
		"bad secret variable":   {func(s *adapter.MCPServers) { (*s)[0].Env[0].FromEnv = "NOT-A-NAME" }, `FromEnv "NOT-A-NAME"`},
		"bad variable name":     {func(s *adapter.MCPServers) { (*s)[0].Env[1].Name = "1LEVEL" }, `invalid or repeated variable "1LEVEL"`},
		"repeated header":       {func(s *adapter.MCPServers) { (*s)[1].Headers = append((*s)[1].Headers, (*s)[1].Headers[0]) }, `repeated header "Authorization"`},
		"multi-line value":      {func(s *adapter.MCPServers) { (*s)[0].Env[1].Value = "a\nb" }, "must be one line"},
	}
	for name, tc := range cases {
		servers := adapterSampleMCPServers()
		tc.edit(&servers)
		supported := []adapter.MCPTransport{adapter.MCPStdio, adapter.MCPHTTP}
		if name == "unsupported transport" {
			supported = []adapter.MCPTransport{adapter.MCPStdio}
		}
		err := servers.Validate(supported)
		if !errors.Is(err, adapter.ErrInvalidMCPServer) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidMCPServer naming %q", name, err, tc.want)
		}
	}
}
