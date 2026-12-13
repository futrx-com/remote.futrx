// Package mcp keeps Remote's list of MCP servers and their secrets, and
// turns them into what a run gets. It is the platform side of the adapter's
// MCP section and Run.MCPServers: the adapter says which transports its CLI
// loads and writes the servers in the CLI's format; this package stores
// them, keeps secrets out of that list, and names the variables secrets
// arrive in.
package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// Service stores MCP servers per owner (a user or a project) and builds the
// servers of a run. Secret settings are kept in the SecretStore; the stored
// servers only say which settings are secret.
type Service struct {
	servers Repository
	secrets SecretStore
}

// Repository stores each owner's servers, without secret values.
type Repository interface {
	Servers(ctx context.Context, owner Owner) ([]Server, error)
	SaveServers(ctx context.Context, owner Owner, servers []Server) error
}

// SecretStore keeps the value of each secret setting, by owner, server, and
// setting name.
type SecretStore interface {
	Secret(ctx context.Context, owner Owner, server, setting string) (string, bool, error)
	SetSecret(ctx context.Context, owner Owner, server, setting, value string) error
	DeleteSecrets(ctx context.Context, owner Owner, server string) error
}

// Owner is who a server belongs to: a user, for all of their chats, or a
// project, for every chat in it.
type Owner struct {
	Kind OwnerKind
	ID   string
}

// OwnerKind names an owner, such as OwnerProject.
type OwnerKind string

// Server is one MCP server as Remote stores it. It has the shape of an
// adapter.MCPServer, but a secret setting keeps no value: its value lives in
// the SecretStore.
type Server struct {
	Name      string
	Transport adapter.MCPTransport
	Command   string
	Args      []string
	Env       []Setting
	URL       string
	Headers   []Setting
}

// Setting is one variable or header of a Server: a plain Value, or a Secret
// whose value is in the SecretStore.
type Setting struct {
	Name   string
	Value  string
	Secret bool
}

// variableNames hands out unique variable names for one run.
type variableNames map[string]bool

// New returns a Service storing servers in servers and their secrets in
// secrets.
func New(servers Repository, secrets SecretStore) *Service {
	return &Service{servers: servers, secrets: secrets}
}

// List returns owner's servers, without secret values.
func (s *Service) List(ctx context.Context, owner Owner) ([]Server, error) {
	return s.servers.Servers(ctx, owner)
}

// Save adds or replaces owner's server, storing the values of its secret
// settings from secrets, by setting name. A secret setting may be left out
// of secrets when it is already stored. It returns adapter.ErrInvalidMCPServer
// for a malformed server.
func (s *Service) Save(ctx context.Context, owner Owner, server Server, secrets map[string]string) error {
	if err := (adapter.MCPServers{server.placeholder()}).Validate([]adapter.MCPTransport{adapter.MCPStdio, adapter.MCPHTTP}); err != nil {
		return err
	}
	servers, err := s.servers.Servers(ctx, owner)
	if err != nil {
		return err
	}
	for _, setting := range server.secretSettings() {
		if value, ok := secrets[setting]; ok {
			if err := s.secrets.SetSecret(ctx, owner, server.Name, setting, value); err != nil {
				return err
			}
		}
	}
	server.Env, server.Headers = withoutSecretValues(server.Env), withoutSecretValues(server.Headers)
	servers = slices.DeleteFunc(servers, func(stored Server) bool { return stored.Name == server.Name })
	return s.servers.SaveServers(ctx, owner, append(servers, server))
}

// Remove deletes owner's server name and its secrets. It returns
// ErrUnknownServer when there is none.
func (s *Service) Remove(ctx context.Context, owner Owner, name string) error {
	servers, err := s.servers.Servers(ctx, owner)
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(servers), func(stored Server) bool { return stored.Name == name })
	if len(kept) == len(servers) {
		return fmt.Errorf("%w: %s", ErrUnknownServer, name)
	}
	if err := s.secrets.DeleteSecrets(ctx, owner, name); err != nil {
		return err
	}
	return s.servers.SaveServers(ctx, owner, kept)
}

// ForRun returns the servers a run gets from owners, widest first so a
// later owner's server replaces an earlier one of the same name. Servers over
// a transport the CLI does not load are left out. Each secret setting names
// a fresh variable, and the returned environment maps those variables to the
// secrets, for the runner to set. It returns ErrMissingSecret when a secret
// was never stored.
func (s *Service) ForRun(ctx context.Context, owners []Owner, transports []adapter.MCPTransport) (adapter.MCPServers, map[string]string, error) {
	type owned struct {
		owner  Owner
		server Server
	}
	var chosen []owned
	for _, owner := range owners {
		servers, err := s.servers.Servers(ctx, owner)
		if err != nil {
			return nil, nil, err
		}
		for _, server := range servers {
			chosen = slices.DeleteFunc(chosen, func(earlier owned) bool { return earlier.server.Name == server.Name })
			chosen = append(chosen, owned{owner: owner, server: server})
		}
	}
	names := variableNames{}
	environment := map[string]string{}
	var run adapter.MCPServers
	for _, entry := range chosen {
		if !slices.Contains(transports, entry.server.Transport) {
			continue
		}
		resolve := func(settings []Setting) ([]adapter.MCPSetting, error) {
			out := make([]adapter.MCPSetting, 0, len(settings))
			for _, setting := range settings {
				if !setting.Secret {
					out = append(out, adapter.MCPSetting{Name: setting.Name, Value: setting.Value})
					continue
				}
				value, ok, err := s.secrets.Secret(ctx, entry.owner, entry.server.Name, setting.Name)
				if err != nil {
					return nil, err
				}
				if !ok {
					return nil, fmt.Errorf("%w: %s %s", ErrMissingSecret, entry.server.Name, setting.Name)
				}
				variable := names.next(entry.server.Name, setting.Name)
				environment[variable] = value
				out = append(out, adapter.MCPSetting{Name: setting.Name, FromEnv: variable})
			}
			return out, nil
		}
		env, err := resolve(entry.server.Env)
		if err != nil {
			return nil, nil, err
		}
		headers, err := resolve(entry.server.Headers)
		if err != nil {
			return nil, nil, err
		}
		server := entry.server.placeholder()
		server.Env, server.Headers = env, headers
		run = append(run, server)
	}
	if err := run.Validate(transports); err != nil {
		return nil, nil, err
	}
	return run, environment, nil
}

// placeholder returns s as an adapter.MCPServer, each secret setting
// referring to a variable named after it, for checking its shape.
func (s Server) placeholder() adapter.MCPServer {
	convert := func(settings []Setting) []adapter.MCPSetting {
		var out []adapter.MCPSetting
		for _, setting := range settings {
			if setting.Secret {
				out = append(out, adapter.MCPSetting{Name: setting.Name, FromEnv: variableName(s.Name, setting.Name)})
			} else {
				out = append(out, adapter.MCPSetting{Name: setting.Name, Value: setting.Value})
			}
		}
		return out
	}
	return adapter.MCPServer{
		Name: s.Name, Transport: s.Transport, Command: s.Command, Args: slices.Clone(s.Args),
		Env: convert(s.Env), URL: s.URL, Headers: convert(s.Headers),
	}
}

// secretSettings returns the names of s's secret settings.
func (s Server) secretSettings() []string {
	var names []string
	for _, setting := range append(slices.Clone(s.Env), s.Headers...) {
		if setting.Secret {
			names = append(names, setting.Name)
		}
	}
	return names
}

// next returns a variable name for server's setting that no earlier call
// returned.
func (n variableNames) next(server, setting string) string {
	name := variableName(server, setting)
	for index := 2; n[name]; index++ {
		name = fmt.Sprintf("%s_%d", variableName(server, setting), index)
	}
	n[name] = true
	return name
}

// variableName returns REMOTE_MCP_<SERVER>_<SETTING>, upper case, with every
// character other than a letter or digit replaced by an underscore.
func variableName(server, setting string) string {
	clean := func(value string) string {
		return strings.Map(func(r rune) rune {
			if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				return r
			}
			return '_'
		}, strings.ToUpper(value))
	}
	return secretVariablePrefix + clean(server) + "_" + clean(setting)
}

// withoutSecretValues returns settings with the value of each secret one
// cleared, so no secret reaches the Repository.
func withoutSecretValues(settings []Setting) []Setting {
	out := slices.Clone(settings)
	for index := range out {
		if out[index].Secret {
			out[index].Value = ""
		}
	}
	return out
}
