package service

import "github.com/futrx-com/remote.futrx.com/internal/features/applications"

// View is the API-safe projection of an Instance: secret env values are
// redacted, non-secret ones are kept.
type View struct {
	applications.Instance
	// EnvPublic contains only non-secret env values, keyed by var name.
	EnvPublic map[string]string `json:"envPublic,omitempty"`
}

// UpgradeOutcome is what happened to one instance when its application's version
// moved. It is reported rather than logged: an upgrade re-runs an install
// script inside a container someone is using, so its result is something the
// administrator who triggered it has to be able to read.
type UpgradeOutcome struct {
	InstanceID string             `json:"instanceId"`
	Name       string             `json:"name"`
	Scope      applications.Scope `json:"scope"`
	ProjectID  string             `json:"projectId,omitempty"`
	// From is the version the instance had recorded; empty for an instance
	// installed before versions were tracked.
	From string `json:"fromVersion,omitempty"`
	To   string `json:"toVersion"`
	// Error is set when the re-install failed. The instance is left in the
	// error state with its old version recorded, so the next upload — or a
	// manual start — tries again rather than skipping it as already current.
	Error string `json:"error,omitempty"`
}

// Credentials is the full connection detail for an installed instance,
// including secret env values (e.g. the generated database password). It is
// only returned through endpoints that have authorized the caller.
type Credentials struct {
	ContainerName string `json:"containerName"`
	// LXDHost is the bridge DNS name other containers connect to, at
	// InternalPort: "<containerName>.lxd".
	LXDHost      string `json:"lxdHost"`
	InternalPort int    `json:"internalPort"`
	ExternalPort int    `json:"externalPort"`
	BindAddress  string `json:"bindAddress"`
	// Canonical fields resolved from the application's Connection descriptor, so the
	// UI can show a uniform user/password/database for every server.
	Username string            `json:"username,omitempty"`
	Password string            `json:"password,omitempty"`
	Database string            `json:"database,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
}

// credentialsOf resolves an instance's connection details from the
// application's Connection descriptor.
func credentialsOf(inst applications.Instance, application Application) Credentials {
	env := declaredEnv(application, inst.Env)
	conn := application.Connection
	username := conn.User
	if conn.UserEnv != "" {
		username = env[conn.UserEnv]
	}
	return Credentials{
		ContainerName: inst.ContainerName,
		LXDHost:       inst.ContainerName + ".lxd",
		InternalPort:  inst.InternalPort,
		ExternalPort:  inst.ExternalPort,
		BindAddress:   inst.BindAddress,
		Username:      username,
		Password:      env[conn.PasswordEnv],
		Database:      env[conn.DatabaseEnv],
		Env:           env,
	}
}
