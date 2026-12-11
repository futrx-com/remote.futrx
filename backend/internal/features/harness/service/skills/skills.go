// Package skills lists the skills a chat can select for a harness: those
// its CLI reads from the folders the harness declares (service.SkillSource),
// and, in a project, the skills Remote ships, which project preparation
// publishes into the project's skills folder. Each harness invokes a
// selected skill its CLI's way; this package only says which exist.
package skills

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"

	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// Catalog lists the skills a harness's CLI can use in a chat, checking that
// the caller may use the chat's project.
type Catalog struct {
	providers Providers
	scanner   Scanner
	projects  ProjectCatalog
	auth      Authorizer
}

// Providers is the harness registry the catalog asks; module.Runtime is
// one.
type Providers interface {
	Lookup(service.ProviderID) service.Provider
	Descriptor(string) (module.Descriptor, bool)
	SupportsScope(string, module.ExecutionScope) bool
	DefaultProvider(module.ExecutionScope) service.ProviderID
}

// Scanner reads the skills in one folder on the server.
type Scanner interface {
	Scan(context.Context, service.SkillFolder) ([]service.Skill, error)
}

// ProjectCatalog finds a project and whether a user may use it.
type ProjectCatalog interface {
	Get(ctx context.Context, id projectservice.ID) (projectservice.Meta, error)
	HasAccess(ctx context.Context, id projectservice.ID, email string) (bool, error)
}

// Authorizer reads the signed-in session and whether its user is an admin.
type Authorizer interface {
	CurrentSession(ctx context.Context, cookieValue string) (*authservice.Session, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
}

// ListQuery asks for the skills of Provider, the scope's default harness
// when empty, in the project ProjectID, or on the server when it is empty,
// for the user signed in with SessionCookie.
type ListQuery struct {
	Provider      service.ProviderID
	ProjectID     projectservice.ID
	SessionCookie string
}

// NewCatalog returns a Catalog over providers, reading folders with
// scanner, and looking projects and sessions up in projects and auth.
func NewCatalog(providers Providers, scanner Scanner, projects ProjectCatalog, auth Authorizer) *Catalog {
	return &Catalog{providers: providers, scanner: scanner, projects: projects, auth: auth}
}

// List returns the skills query asks for, sorted by name: for a project,
// once the caller is allowed to use it, the project's skills and Remote's,
// and the CLI's portable ones; on the server, the CLI's own. It returns
// ErrInvalidProvider for a harness that is unknown or does not run there,
// and the project errors of this package.
func (c *Catalog) List(ctx context.Context, query ListQuery) ([]service.Skill, error) {
	scope := module.ScopeHost
	if query.ProjectID != "" {
		scope = module.ScopeProject
	}
	provider := query.Provider
	if provider == "" {
		provider = c.providers.DefaultProvider(scope)
	}
	workspace := ""
	if query.ProjectID != "" {
		meta, err := c.allowedProject(ctx, query)
		if err != nil {
			return nil, err
		}
		workspace = meta.Cwd
	}
	return c.list(ctx, provider, scope, workspace)
}

// allowedProject returns the project query names once its session's user
// may use it: an admin, or a member.
func (c *Catalog) allowedProject(ctx context.Context, query ListQuery) (projectservice.Meta, error) {
	if c.projects == nil || c.auth == nil {
		return projectservice.Meta{}, ErrProjectLookupUnavailable
	}
	meta, err := c.projects.Get(ctx, query.ProjectID)
	if errors.Is(err, project.ErrNotFound) {
		return projectservice.Meta{}, ErrProjectNotFound
	}
	if err != nil {
		return projectservice.Meta{}, err
	}
	session, err := c.auth.CurrentSession(ctx, query.SessionCookie)
	if err != nil || session == nil {
		return projectservice.Meta{}, ErrAuthenticationRequired
	}
	email := strings.ToLower(strings.TrimSpace(session.Email))
	if email == "" {
		return projectservice.Meta{}, ErrAuthenticationRequired
	}
	if isAdmin, _ := c.auth.IsAdmin(ctx, email); !isAdmin {
		if allowed, _ := c.projects.HasAccess(ctx, meta.ID, email); !allowed {
			return projectservice.Meta{}, ErrProjectAccessDenied
		}
	}
	return meta, nil
}

// list returns provider's skills in scope: those in the folders its
// provider reads skills from for workspace, and in a project Remote's, each
// once and sorted by name.
func (c *Catalog) list(ctx context.Context, provider service.ProviderID, scope module.ExecutionScope, workspace string) ([]service.Skill, error) {
	descriptor, ok := c.providers.Descriptor(string(provider))
	if !service.ValidProviderID(provider) || !ok || !c.providers.SupportsScope(string(provider), scope) {
		return nil, ErrInvalidProvider
	}
	skills := []service.Skill{}
	source, ok := c.providers.Lookup(provider).(service.SkillSource)
	if descriptor.Features.Skills == module.SkillsNone || !ok {
		return skills, nil
	}
	for _, folder := range source.SkillFolders(workspace) {
		found, err := c.scanner.Scan(ctx, folder)
		if err != nil {
			return nil, err
		}
		skills = append(skills, found...)
	}
	if workspace != "" {
		skills = withRemoteSkills(skills)
	}
	for index := range skills {
		skills[index].Provider = provider
	}
	skills = distinct(skills)
	sort.SliceStable(skills, func(i, j int) bool {
		left, right := strings.ToLower(skills[i].Name), strings.ToLower(skills[j].Name)
		if left == right {
			return skills[i].Source < skills[j].Source
		}
		return left < right
	})
	return skills, nil
}

// withRemoteSkills marks the project's copies of the skills Remote ships as
// Remote's, and adds those not published to the project yet.
func withRemoteSkills(skills []service.Skill) []service.Skill {
	for _, shipped := range provisioning.DefaultSkills() {
		command := strings.TrimSpace(shipped.Command)
		if command == "" {
			continue
		}
		published := false
		for index, skill := range skills {
			if skill.Source == service.SkillSourceProject && strings.EqualFold(skill.Command, command) {
				skills[index].Source, published = service.SkillSourceRemote, true
			}
		}
		if published {
			continue
		}
		skill := service.Skill{Command: command, Source: service.SkillSourceRemote}
		for _, asset := range shipped.Assets {
			if asset.Path == FileName {
				skill.Name, skill.Description = Parse(asset.Content)
			}
		}
		if strings.TrimSpace(skill.Name) == "" {
			skill.Name = command
		}
		skills = append(skills, skill)
	}
	return skills
}

// distinct returns skills with each command of a source once, the first
// found winning: a CLI reads its folders in order, and a linked folder
// holds the same skills as its target.
func distinct(skills []service.Skill) []service.Skill {
	seen := map[string]bool{}
	out := make([]service.Skill, 0, len(skills))
	for _, skill := range skills {
		command := strings.TrimSpace(skill.Command)
		if command == "" {
			command = strings.TrimSpace(skill.Name)
		}
		key := strings.ToLower(skill.Source) + "\x00" + strings.ToLower(command)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, skill)
	}
	return out
}

// Parse returns the name and description a SKILL.md gives: from its front
// matter, or, without one, its first title for the name.
func Parse(content []byte) (name, description string) {
	scanner := bufio.NewScanner(bytes.NewReader(content))
	scanner.Buffer(make([]byte, 0, 4096), MaxFileBytes)
	inFrontMatter, sawFrontMatter := false, false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == frontMatterFence {
			if sawFrontMatter {
				break
			}
			sawFrontMatter, inFrontMatter = true, true
			continue
		}
		if !inFrontMatter {
			if strings.HasPrefix(line, headingPrefix) && name == "" {
				name = strings.TrimSpace(strings.TrimPrefix(line, headingPrefix))
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "name":
			name = unquote(value)
		case "description":
			description = unquote(value)
		}
	}
	return strings.TrimSpace(name), description
}

// unquote returns a YAML scalar without its surrounding quotes and spaces.
func unquote(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	return strings.TrimSpace(value)
}
