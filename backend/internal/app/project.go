// Package app connects feature implementations to their consumers.
package app

import (
	"context"
	"fmt"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	projecttransport "github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
)

// ProjectRepositories holds the three file repositories used by the server and offline upgrade command.
type ProjectRepositories struct {
	Projects projectservice.Repository
	Access   projectservice.AccessRepository
	Secrets  projectservice.SecretsRepository
}

// ProjectHTTP configures routes that share the project membership gate.
type ProjectHTTP struct {
	PublicHostname         string
	AuthenticationDisabled bool
	Members                projectservice.RegisteredUsers
	Applications           interface {
		HandleProject(http.ResponseWriter, *http.Request, string, []string)
	}
	ApplicationTargets *applicationsservice.Service
	Usage              interface {
		HandleProjectSummary(http.ResponseWriter, *http.Request, string)
	}
	Shares interface {
		HandleProject(http.ResponseWriter, *http.Request, projectservice.ID, string, []string) error
	}
}

// NewProjectRepositories opens the project's metadata, secret, and membership stores.
func NewProjectRepositories(dataDir, workspaceRoot string) (ProjectRepositories, error) {
	projects, err := projectstorage.NewWithWorkspaceRoot(dataDir, workspaceRoot)
	if err != nil {
		return ProjectRepositories{}, fmt.Errorf("init project store: %w", err)
	}
	secrets, err := projectstorage.NewSecretStore(dataDir)
	if err != nil {
		return ProjectRepositories{}, fmt.Errorf("init project secrets store: %w", err)
	}
	access, err := projectstorage.NewAccessStore(dataDir)
	if err != nil {
		return ProjectRepositories{}, fmt.Errorf("init project access store: %w", err)
	}
	return ProjectRepositories{Projects: projects, Secrets: secrets, Access: access}, nil
}

// NewProjectHandler connects the authorized project router to each feature's HTTP entry point.
func NewProjectHandler(projects *projectservice.Service, routes ProjectHTTP) *projecttransport.Handler {
	config := projecttransport.Config{
		PublicHostname:         routes.PublicHostname,
		AuthenticationDisabled: routes.AuthenticationDisabled,
		Members:                routes.Members,
		Subroutes: map[string]projecttransport.Subroute{
			"usage":                   routes.usage,
			"applications":            routes.applications,
			projectshare.RouteSegment: routes.shares,
		},
	}
	if routes.ApplicationTargets != nil {
		config.ApplicationSubdomain = func(ctx context.Context, id, label string) (string, bool, error) {
			target, available, err := routes.ApplicationTargets.ProjectWebTargetBySubdomain(ctx, id, label)
			return target.Subdomain, available, err
		}
	}
	return projecttransport.New(projects, config)
}

// usage serves the project's usage ledger.
func (routes ProjectHTTP) usage(w http.ResponseWriter, r *http.Request, id projectservice.ID, _ string, _ []string) error {
	if routes.Usage == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "usage ledger unavailable")
		return nil
	}
	routes.Usage.HandleProjectSummary(w, r, string(id))
	return nil
}

// applications delegates project application management.
func (routes ProjectHTTP) applications(w http.ResponseWriter, r *http.Request, id projectservice.ID, _ string, parts []string) error {
	if routes.Applications == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return nil
	}
	routes.Applications.HandleProject(w, r, string(id), parts)
	return nil
}

// shares delegates public preview link management.
func (routes ProjectHTTP) shares(w http.ResponseWriter, r *http.Request, id projectservice.ID, email string, parts []string) error {
	if routes.Shares == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, projectshare.ErrUnavailable.Error())
		return nil
	}
	return routes.Shares.HandleProject(w, r, id, email, parts[2:])
}
