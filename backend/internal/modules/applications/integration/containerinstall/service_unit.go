package containerinstall

import (
	"context"
	"encoding/base64"
	"fmt"
	"path"
	"strconv"
	"strings"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// serviceUnits materializes an application's manifest service as files owned
// by Remote inside the container, and controls the unit.
type serviceUnits struct {
	cli       containerCLI
	publisher *corelxd.Publisher
}

// install materializes the manifest's service declaration as files owned by
// Remote, then enables and restarts the unit. Application install scripts
// never need to write systemd configuration or duplicate lifecycle behavior.
func (u serviceUnits) install(ctx context.Context, spec service.InstallSpec) error {
	unitService := spec.Application.Service
	if unitService == nil {
		return nil
	}

	configDir := path.Join(applications.ServiceConfigRoot, unitService.Name)
	if out, err := u.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout,
		"install", "-d", "-m", "755", configDir, applications.WorkspaceIdleRoot); err != nil {
		return fmt.Errorf("prepare service %s in %s: %w; output: %s",
			unitService.Name, spec.Instance.ContainerName, err, tail(out))
	}

	environment := serviceEnvironment(spec)
	unit := serviceUnit(spec, path.Join(configDir, "environment"))
	if err := u.publisher.PushVerified(ctx, spec.Instance.ContainerName, environment,
		path.Join(configDir, ".environment.sha256"), "600", path.Join(configDir, "environment")); err != nil {
		return fmt.Errorf("publish service %s environment: %w", unitService.Name, err)
	}
	if err := u.publisher.PushVerified(ctx, spec.Instance.ContainerName, unit,
		path.Join(configDir, ".unit.sha256"), "644", serviceUnitPath(unitService.Name)); err != nil {
		return fmt.Errorf("publish service %s unit: %w", unitService.Name, err)
	}
	if err := u.publisher.PushVerified(ctx, spec.Instance.ContainerName, []byte(unitService.Name+"\n"),
		path.Join(configDir, ".idle.sha256"), "644", path.Join(applications.WorkspaceIdleRoot, unitService.Name)); err != nil {
		return fmt.Errorf("publish service %s idle declaration: %w", unitService.Name, err)
	}

	if out, err := u.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, "systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("reload systemd for %s in %s: %w; output: %s",
			unitService.Name, spec.Instance.ContainerName, err, tail(out))
	}
	if out, err := u.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, "systemctl", "enable", unitService.Name); err != nil {
		return fmt.Errorf("enable %s in %s: %w; output: %s",
			unitService.Name, spec.Instance.ContainerName, err, tail(out))
	}
	if out, err := u.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, "systemctl", "restart", unitService.Name); err != nil {
		return fmt.Errorf("restart %s in %s: %w; output: %s",
			unitService.Name, spec.Instance.ContainerName, err, tail(out))
	}
	return nil
}

// start enables and starts the application's systemd unit. A global app's own
// container was just started and brings its enabled units up with it; a project
// app shares a container that stays up, so its unit is exactly what Stop
// stopped and disabled. Either way this is a no-op on an enabled, running unit.
func (u serviceUnits) start(ctx context.Context, spec service.InstallSpec) error {
	name := spec.Application.ServiceName()
	if name == "" {
		return nil
	}
	out, err := u.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, "systemctl", "enable", "--now", name)
	if err != nil {
		return fmt.Errorf("start %s in %s: %w; output: %s", name, spec.Instance.ContainerName, err, tail(out))
	}
	return nil
}

// removeFiles deletes only files managed by the unit publisher.
func (u serviceUnits) removeFiles(ctx context.Context, spec service.InstallSpec) error {
	name := spec.Application.ServiceName()
	if name == "" {
		return nil
	}
	dir := path.Join(applications.ServiceConfigRoot, name)
	for _, cmd := range [][]string{
		{"rm", "-f", serviceUnitPath(name), path.Join(applications.WorkspaceIdleRoot, name), path.Join(dir, "environment"), path.Join(dir, ".environment.sha256"), path.Join(dir, ".unit.sha256"), path.Join(dir, ".idle.sha256")},
		{"sh", "-ec", `if [ -d "$1" ]; then rmdir --ignore-fail-on-non-empty -- "$1"; fi`, "remove-service-dir", dir},
		{"systemctl", "daemon-reload"},
	} {
		if _, err := u.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, cmd...); err != nil {
			return fmt.Errorf("remove service %s: %w", name, err)
		}
	}
	return nil
}

// serviceEnvironment renders the service's environment file: each declared
// variable with its install input base64 encoded.
func serviceEnvironment(spec service.InstallSpec) []byte {
	var contents strings.Builder
	for _, variable := range spec.Application.Service.Environment {
		contents.WriteString(variable.Key)
		contents.WriteByte('=')
		contents.WriteString(base64.StdEncoding.EncodeToString([]byte(spec.Instance.Env[variable.FromEnv])))
		contents.WriteByte('\n')
	}
	return []byte(contents.String())
}

// serviceUnit renders the systemd unit for the manifest's service.
func serviceUnit(spec service.InstallSpec, environmentPath string) []byte {
	unitService := spec.Application.Service
	description := unitService.Description
	if description == "" {
		description = spec.Application.Name
	}
	command := make([]string, len(unitService.Command))
	for index, argument := range unitService.Command {
		argument = strings.ReplaceAll(argument, applications.InternalPortPlaceholder, strconv.Itoa(spec.Instance.InternalPort))
		command[index] = systemdArgument(argument)
	}

	var unit strings.Builder
	fmt.Fprintf(&unit, "[Unit]\nDescription=%s\nAfter=network.target\n\n", systemdValue(description))
	unit.WriteString("[Service]\nType=simple\n")
	fmt.Fprintf(&unit, "EnvironmentFile=%s\nExecStart=%s\n", environmentPath, strings.Join(command, " "))
	if unitService.Restart != "" {
		fmt.Fprintf(&unit, "Restart=%s\n", unitService.Restart)
	}
	if unitService.RestartSec > 0 {
		fmt.Fprintf(&unit, "RestartSec=%ds\n", unitService.RestartSec)
	}
	if unitService.User != "" {
		fmt.Fprintf(&unit, "User=%s\n", unitService.User)
	}
	if unitService.Group != "" {
		fmt.Fprintf(&unit, "Group=%s\n", unitService.Group)
	}
	if unitService.Hardening.NoNewPrivileges {
		unit.WriteString("NoNewPrivileges=true\n")
	}
	if unitService.Hardening.PrivateTmp {
		unit.WriteString("PrivateTmp=true\n")
	}
	if unitService.Hardening.ProtectHome {
		unit.WriteString("ProtectHome=true\n")
	}
	if unitService.Hardening.ProtectSystem != "" {
		fmt.Fprintf(&unit, "ProtectSystem=%s\n", unitService.Hardening.ProtectSystem)
	}
	unit.WriteString("\n[Install]\nWantedBy=multi-user.target\n")
	return []byte(unit.String())
}

// systemdArgument quotes one ExecStart argument.
func systemdArgument(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + systemdValue(value) + `"`
}

// systemdValue escapes systemd's specifier and variable expansion.
func systemdValue(value string) string {
	value = strings.ReplaceAll(value, "%", "%%")
	return strings.ReplaceAll(value, "$", "$$")
}

// serviceUnitPath is where the unit of service name is written.
func serviceUnitPath(name string) string {
	return path.Join(applications.ServiceUnitRoot, name+".service")
}
