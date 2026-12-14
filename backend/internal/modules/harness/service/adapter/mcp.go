package adapter

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// MCPServers are the MCP servers Remote gives a run, described the same way
// for every CLI. Remote keeps one list; each adapter whose manifest lists
// MCP.Transports writes it in its CLI's own format, such as a config file in
// LaunchSpec.TempFiles named by a flag, or config overrides.
//
// No secret is ever in this list. A setting that needs one names, in
// FromEnv, the environment variable the platform puts the secret in for the
// run, and the adapter writes a reference to that variable in its CLI's
// syntax, never the value.
type MCPServers []MCPServer

// MCPServer is one MCP server: a process the CLI starts (MCPStdio) or an
// endpoint it calls (MCPHTTP).
type MCPServer struct {
	// Name identifies the server to the agent and prefixes its tools.
	Name      string
	Transport MCPTransport
	// Command and Args start an MCPStdio server.
	Command string
	Args    []string
	// Env are an MCPStdio server's environment variables.
	Env []MCPSetting
	// URL is an MCPHTTP server's endpoint.
	URL string
	// Headers are sent with each request to an MCPHTTP server.
	Headers []MCPSetting
}

// MCPTransport names how the CLI reaches an MCP server, such as MCPStdio.
type MCPTransport string

// MCPSupport is the manifest's MCP section: which kinds of MCP server the
// CLI can load. Like Skills, it describes the CLI, not the servers: those
// are Remote's, given to each run as Run.MCPServers.
type MCPSupport struct {
	// Transports lists the kinds of server the CLI loads, such as MCPStdio
	// and MCPHTTP. Empty means the CLI gets no MCP servers.
	Transports []MCPTransport
}

// MCPSetting is one environment variable or header of an MCP server: a plain
// Value, or FromEnv naming the run's environment variable that holds a
// secret. Exactly one is set.
type MCPSetting struct {
	Name    string
	Value   string
	FromEnv string
}

// mcpServerNamePattern is the shape of an MCP server name: letters, digits,
// underscores, and hyphens, which every CLI accepts in tool names.
var mcpServerNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// headerNamePattern is the shape of an HTTP header name (an RFC 9110 token).
var headerNamePattern = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

// Validate returns ErrInvalidMCPServer listing every rule s breaks: names
// must be unique, transports among supported, and each server well formed.
func (s MCPServers) Validate(supported []MCPTransport) error {
	var problems []string
	names := map[string]bool{}
	for _, server := range s {
		if names[server.Name] {
			problems = append(problems, fmt.Sprintf("MCP server %q is listed twice", server.Name))
		}
		names[server.Name] = true
		if server.Transport.valid() && !slices.Contains(supported, server.Transport) {
			problems = append(problems, fmt.Sprintf("MCP server %q: this CLI does not support %s servers", server.Name, server.Transport))
		}
		problems = append(problems, server.problems()...)
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrInvalidMCPServer, strings.Join(problems, "; "))
}

// secretEnvironment returns the variables the servers' secrets arrive in.
func (s MCPServers) secretEnvironment() []string {
	var names []string
	for _, server := range s {
		for _, setting := range append(slices.Clone(server.Env), server.Headers...) {
			if setting.FromEnv != "" {
				names = append(names, setting.FromEnv)
			}
		}
	}
	return names
}

// problems returns what s breaks: a name of the allowed shape, a known
// transport with only its own fields (a command for stdio, an HTTP or HTTPS
// URL for http), and well-formed settings.
func (s MCPServer) problems() []string {
	var problems []string
	if !mcpServerNamePattern.MatchString(s.Name) {
		problems = append(problems, fmt.Sprintf("MCP server name %q must be letters, digits, '_' or '-'", s.Name))
	}
	switch s.Transport {
	case MCPStdio:
		if strings.TrimSpace(s.Command) == "" {
			problems = append(problems, fmt.Sprintf("MCP server %q needs a Command", s.Name))
		}
		if s.URL != "" || len(s.Headers) > 0 {
			problems = append(problems, fmt.Sprintf("stdio MCP server %q has no URL or Headers", s.Name))
		}
	case MCPHTTP:
		link, err := url.Parse(s.URL)
		if err != nil || (link.Scheme != "https" && link.Scheme != "http") || link.Host == "" {
			problems = append(problems, fmt.Sprintf("MCP server %q needs an absolute HTTP or HTTPS URL", s.Name))
		}
		if s.Command != "" || len(s.Args) > 0 || len(s.Env) > 0 {
			problems = append(problems, fmt.Sprintf("http MCP server %q has no Command, Args, or Env", s.Name))
		}
	default:
		problems = append(problems, fmt.Sprintf("MCP server %q has unknown transport %q", s.Name, s.Transport))
	}
	problems = append(problems, settingProblems(s.Name, "variable", s.Env, environmentNamePattern)...)
	return append(problems, settingProblems(s.Name, "header", s.Headers, headerNamePattern)...)
}

// valid reports whether t is MCPStdio or MCPHTTP.
func (t MCPTransport) valid() bool {
	return t == MCPStdio || t == MCPHTTP
}

// problems returns the unknown or repeated transports of m.
func (m MCPSupport) problems() []string {
	var problems []string
	for index, transport := range m.Transports {
		if !transport.valid() || slices.Index(m.Transports, transport) != index {
			problems = append(problems, fmt.Sprintf("MCP.Transports has an unknown or repeated transport %q", transport))
		}
	}
	return problems
}

// settingProblems returns what the settings of server break: unique names
// of the shape names allows, exactly one of Value and FromEnv, a FromEnv
// that is a variable name, and a value on one line.
func settingProblems(server, kind string, settings []MCPSetting, names *regexp.Regexp) []string {
	var problems []string
	seen := map[string]bool{}
	for _, setting := range settings {
		if !names.MatchString(setting.Name) || seen[setting.Name] {
			problems = append(problems, fmt.Sprintf("MCP server %q has an invalid or repeated %s %q", server, kind, setting.Name))
		}
		seen[setting.Name] = true
		if (setting.Value == "") == (setting.FromEnv == "") {
			problems = append(problems, fmt.Sprintf("MCP server %q %s %q needs exactly one of Value and FromEnv", server, kind, setting.Name))
		}
		if setting.FromEnv != "" && !environmentNamePattern.MatchString(setting.FromEnv) {
			problems = append(problems, fmt.Sprintf("MCP server %q %s %q: FromEnv %q is not a variable name", server, kind, setting.Name, setting.FromEnv))
		}
		if strings.ContainsAny(setting.Value, "\r\n\x00") {
			problems = append(problems, fmt.Sprintf("MCP server %q %s %q must be one line", server, kind, setting.Name))
		}
	}
	return problems
}
