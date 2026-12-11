package adapter

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// sampleMCPServers is one valid server of each transport, each with a
// secret passed by variable name.
func sampleMCPServers() MCPServers {
	return MCPServers{
		{
			Name: "github", Transport: MCPStdio, Command: "npx", Args: []string{"-y", "@acme/github-mcp"},
			Env: []MCPSetting{{Name: "GITHUB_TOKEN", FromEnv: "REMOTE_MCP_GITHUB_TOKEN"}, {Name: "LOG_LEVEL", Value: "warn"}},
		},
		{
			Name: "docs", Transport: MCPHTTP, URL: "https://docs.acme.example/mcp",
			Headers: []MCPSetting{{Name: "Authorization", FromEnv: "REMOTE_MCP_DOCS_AUTH"}},
		},
	}
}

// TestMCPServersValidateAcceptsSupportedServers checks valid servers and the
// variables their secrets arrive in.
func TestMCPServersValidateAcceptsSupportedServers(t *testing.T) {
	servers := sampleMCPServers()
	if err := servers.Validate([]MCPTransport{MCPStdio, MCPHTTP}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if got := servers.secretEnvironment(); !slices.Equal(got, []string{"REMOTE_MCP_GITHUB_TOKEN", "REMOTE_MCP_DOCS_AUTH"}) {
		t.Fatalf("secretEnvironment() = %q", got)
	}
	if err := (MCPServers{}).Validate(nil); err != nil {
		t.Fatalf("Validate() with no servers = %v", err)
	}
}

// TestMCPServersValidateReportsEveryProblem checks each rule.
func TestMCPServersValidateReportsEveryProblem(t *testing.T) {
	cases := map[string]struct {
		edit func(*MCPServers)
		want string
	}{
		"unsupported transport": {func(s *MCPServers) { *s = (*s)[1:] }, "does not support http servers"},
		"repeated name":         {func(s *MCPServers) { (*s)[1].Name = "github" }, `"github" is listed twice`},
		"bad name":              {func(s *MCPServers) { (*s)[0].Name = "git hub" }, "must be letters, digits"},
		"unknown transport":     {func(s *MCPServers) { (*s)[0].Transport = "grpc" }, `unknown transport "grpc"`},
		"no command":            {func(s *MCPServers) { (*s)[0].Command = " " }, "needs a Command"},
		"stdio with url":        {func(s *MCPServers) { (*s)[0].URL = "https://x.example" }, "has no URL or Headers"},
		"relative url":          {func(s *MCPServers) { (*s)[1].URL = "/mcp" }, "absolute HTTP or HTTPS URL"},
		"http with command":     {func(s *MCPServers) { (*s)[1].Command = "npx" }, "has no Command, Args, or Env"},
		"value and secret":      {func(s *MCPServers) { (*s)[0].Env[1].FromEnv = "LEVEL_SECRET" }, "exactly one of Value and FromEnv"},
		"neither":               {func(s *MCPServers) { (*s)[0].Env[1].Value = "" }, "exactly one of Value and FromEnv"},
		"bad secret variable":   {func(s *MCPServers) { (*s)[0].Env[0].FromEnv = "NOT-A-NAME" }, `FromEnv "NOT-A-NAME"`},
		"bad variable name":     {func(s *MCPServers) { (*s)[0].Env[1].Name = "1LEVEL" }, `invalid or repeated variable "1LEVEL"`},
		"repeated header":       {func(s *MCPServers) { (*s)[1].Headers = append((*s)[1].Headers, (*s)[1].Headers[0]) }, `repeated header "Authorization"`},
		"multi-line value":      {func(s *MCPServers) { (*s)[0].Env[1].Value = "a\nb" }, "must be one line"},
	}
	for name, tc := range cases {
		servers := sampleMCPServers()
		tc.edit(&servers)
		supported := []MCPTransport{MCPStdio, MCPHTTP}
		if name == "unsupported transport" {
			supported = []MCPTransport{MCPStdio}
		}
		err := servers.Validate(supported)
		if !errors.Is(err, ErrInvalidMCPServer) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidMCPServer naming %q", name, err, tc.want)
		}
	}
}
