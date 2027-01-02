// Package containerinstall realizes installed applications inside LXD
// containers through the lxc CLI: it launches the dedicated container of a
// global copy, runs the install script, writes and controls the systemd
// service, publishes skills, and adds the host proxy device.
package containerinstall

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// Installer realizes service.Installer against the LXD CLI. It owns everything
// lxc-facing for an app: launching the dedicated container (global scope),
// running the install script, systemd control, and the host proxy device.
type Installer struct {
	cli        containerCLI
	catalog    Catalog
	hostTools  HostTools
	units      serviceUnits
	managed    managedPublisher
	futrxApps  futrxAppRunner
	migrations []InstanceMigration
}

// InstanceMigration completes pending work once an instance can reach its container.
type InstanceMigration func(context.Context, applications.Instance) error

// Runner runs lxc commands. It is the method set of the container command
// runner the wiring passes in.
type Runner interface {
	Available() bool
	Run(ctx context.Context, args ...string) (string, error)
	RunStdin(ctx context.Context, stdin io.Reader, args ...string) (string, error)
}

// Catalog is what the installer reads from the application catalog: the
// scripts it runs and the skills it publishes. *service.Catalog implements it.
type Catalog interface {
	Script(id string) ([]byte, bool)
	UninstallScript(id string) ([]byte, bool)
	Skill(id, name string) ([]byte, bool)
	// FutrxAppFiles returns the verified release files of a FutrX app.
	FutrxAppFiles(id string) (map[string][]byte, error)
}

// HostTools installs the executables an application needs on the Remote host
// itself. The module's hosttools.Installer implements it.
type HostTools interface {
	Ensure(context.Context, []service.HostTool) error
}

var _ service.Installer = (*Installer)(nil)

// New returns an Installer that runs lxc through runner, reads scripts and
// skills from catalog, and installs host tools through hostTools. Pending
// migrations run before any managed files change.
func New(runner Runner, catalog Catalog, hostTools HostTools, migrations ...InstanceMigration) *Installer {
	cli := containerCLI{runner: runner}
	publisher := corelxd.NewPublisher(runner)
	return &Installer{
		cli:        cli,
		migrations: migrations,
		catalog:    catalog,
		hostTools:  hostTools,
		units:      serviceUnits{cli: cli, publisher: publisher},
		managed:    managedPublisher{cli: cli, catalog: catalog},
		futrxApps:  futrxAppRunner{cli: cli, catalog: catalog},
	}
}

// WithPublicHost names the host FutrX apps are served under and returns the
// Installer. Without it they cannot be installed.
func (in *Installer) WithPublicHost(host string) *Installer {
	in.futrxApps.publicHost = host
	return in
}

// Install converges the application's container programs, optional custom
// installer, manifest service, health check, and host proxy in that order.
func (in *Installer) Install(ctx context.Context, spec service.InstallSpec) error {
	service.ReportInstallProgress(ctx, "host-tools", "Preparing host dependencies")
	if err := in.ensureHostTools(ctx, spec); err != nil {
		return err
	}
	service.ReportInstallProgress(ctx, "container", "Preparing the application container")
	if err := in.ensureContainer(ctx, spec); err != nil {
		return err
	}
	if spec.Instance.ApplicationID == spec.Application.ID && spec.Instance.ApplicationVersion != spec.Application.Version {
		for _, migrate := range in.migrations {
			if err := migrate(ctx, spec.Instance); err != nil {
				return err
			}
		}
	}
	if err := in.managed.reconcile(ctx, spec, "check"); err != nil {
		return err
	}
	service.ReportInstallProgress(ctx, "installing", "Installing application programs and dependencies")
	if err := in.runInstallScript(ctx, spec); err != nil {
		return err
	}
	if spec.Application.FutrxApp == nil {
		// This version dropped the FutrX app. Retire it before the service,
		// which may take over its port.
		if err := in.futrxApps.remove(ctx, spec); err != nil {
			return err
		}
	}
	if err := in.futrxApps.hold(ctx, spec); err != nil {
		return err
	}
	if err := in.units.retire(ctx, spec); err != nil {
		return err
	}
	service.ReportInstallProgress(ctx, "service", "Configuring and starting the application service")
	if err := in.units.install(ctx, spec); err != nil {
		return err
	}
	service.ReportInstallProgress(ctx, "health", "Checking that the application is ready")
	if err := in.awaitHealthy(ctx, spec); err != nil {
		return err
	}
	if err := in.futrxApps.deploy(ctx, spec); err != nil {
		return err
	}
	service.ReportInstallProgress(ctx, "skills", "Publishing application skills")
	if err := in.managed.publish(ctx, spec); err != nil {
		return err
	}
	service.ReportInstallProgress(ctx, "connection", "Configuring the application connection")
	if err := in.cli.ensureProxy(ctx, spec.Instance); err != nil {
		return err
	}
	return in.managed.reconcile(ctx, spec, "prune")
}

// InspectProjectApp checks the managed files, service and declared health
// probe without replacing a live proxy or rerunning an installation script.
// Paths and unit names travel as arguments, never interpolated shell source.
func (in *Installer) InspectProjectApp(ctx context.Context, spec service.InstallSpec) (service.ProjectAppState, error) {
	app := spec.Application
	args := []string{"sh", "-c", `
unit=$1
shift
for file do
    if [ ! -f "$file" ]; then echo missing; exit 0; fi
done
if [ -n "$unit" ] && ! systemctl is-active --quiet "$unit"; then echo inactive; exit 0; fi
echo ready
`, "check-project-app", app.ServiceName()}
	if app.Service != nil {
		args = append(args, serviceUnitPath(app.ServiceName()))
	}
	if app.Container != nil {
		args = append(args, path.Join(applications.ContainerBuildMarkerDir, app.ID+".build"))
		commands := app.Container.Commands
		if len(commands) == 0 {
			commands = []string{app.ID}
		}
		for _, command := range commands {
			args = append(args, path.Join("/usr/local/bin", command))
		}
	}
	for _, skill := range app.Skills {
		root := path.Join(applications.ContainerSkillsRoot, skill)
		args = append(args, path.Join(root, applications.SkillFile), path.Join(root, ".skill.sha256"))
	}
	var state service.ProjectAppState
	if app.Service != nil || app.Container != nil || len(app.Skills) > 0 {
		out, err := in.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, args...)
		if err != nil {
			return state, fmt.Errorf("inspect application files: %w", err)
		}
		switch strings.TrimSpace(out) {
		case "missing":
			return state, nil
		case "inactive":
			return service.ProjectAppState{Installed: true}, nil
		case "ready":
			state.Installed = true
		default:
			return state, fmt.Errorf("unexpected application check result")
		}
	}
	if command := healthCommand(spec); command != "" {
		if _, err := in.cli.exec(ctx, spec.Instance.ContainerName, scriptEnv(spec), applications.HealthcheckTimeout, "sh", "-c", command); err != nil {
			return state, ctx.Err()
		}
		state.Installed = true
	}
	if app.FutrxApp != nil {
		return in.futrxApps.inspect(ctx, spec)
	}
	state.Healthy = true
	return state, nil
}

// Start brings a previously-installed app back up. It repairs everything an
// install put outside the container's own filesystem — the host tools it
// depends on, the skills it publishes into the workspace, the proxy device that
// exposes it — and starts its service.
//
// It deliberately does not re-run the install script. That script provisions
// the app: on an Ubuntu container it is an apt-get, and paying for one every
// time an app is switched on turns a start into a minutes-long operation that
// can also fail for reasons that have nothing to do with starting. Bringing an
// out-of-date instance up to its application's version is a separate decision the
// service already makes, and it routes that case to Install.
func (in *Installer) Start(ctx context.Context, spec service.InstallSpec) error {
	if err := in.ensureHostTools(ctx, spec); err != nil {
		return err
	}
	if err := in.ensureContainer(ctx, spec); err != nil {
		return err
	}
	// A stopped project application keeps its database record when the project
	// container is replaced. Reinstall it on first start if its unit disappeared
	// with the old root filesystem.
	if name := spec.Application.ServiceName(); name != "" {
		if _, err := in.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout,
			"test", "-f", serviceUnitPath(name)); err != nil {
			return in.Install(ctx, spec)
		}
	}
	if err := in.managed.publish(ctx, spec); err != nil {
		return err
	}
	if err := in.units.start(ctx, spec); err != nil {
		return err
	}
	if err := in.awaitHealthy(ctx, spec); err != nil {
		return err
	}
	// A replaced container no longer holds the release.
	if installed, err := in.futrxApps.start(ctx, spec); err != nil {
		return err
	} else if !installed {
		return in.Install(ctx, spec)
	}
	return in.cli.ensureProxy(ctx, spec.Instance)
}

// Stop stops the app and releases its host port. Global apps stop their whole
// dedicated container; project apps stop just the systemd service.
func (in *Installer) Stop(ctx context.Context, spec service.InstallSpec) error {
	inst := spec.Instance
	// Remove the proxy first so the host port is freed even if the container
	// is already gone.
	if err := in.cli.removeDevice(ctx, inst.ContainerName, inst.DeviceName); err != nil {
		return err
	}
	if inst.Scope == applications.ScopeGlobal {
		_, _ = in.cli.run(ctx, applications.ContainerControlTimeout, "stop", "--force", inst.ContainerName)
		return nil
	}
	if inst.FutrxAppBuild() != "" {
		// Keep the files of a service the pending update drops. The next
		// attempt may have to bring it back. The service that update declares
		// may belong to something else. If it was installed, the app's own
		// stop knows it.
		return errors.Join(in.futrxApps.stop(ctx, spec), in.units.disableUnit(ctx, inst.ContainerName, inst.ServiceName))
	}
	// A failed update can leave the service its new version dropped.
	if err := in.units.retire(ctx, spec); err != nil {
		return err
	}
	if svcName := spec.Application.ServiceName(); svcName != "" {
		_, _ = in.cli.exec(ctx, inst.ContainerName, nil, applications.ContainerControlTimeout, "systemctl", "stop", svcName)
	}
	return nil
}

// Expose (re)creates only the proxy device, leaving the running service
// untouched. Used to change the external port cheaply.
func (in *Installer) Expose(ctx context.Context, spec service.InstallSpec) error {
	return in.cli.ensureProxy(ctx, spec.Instance)
}

// Uninstall removes the proxy device and, for global scope, deletes the
// dedicated container outright. For project scope it stops the service and
// runs optional application-owned cleanup before removing Remote's unit files.
func (in *Installer) Uninstall(ctx context.Context, spec service.InstallSpec) error {
	inst := spec.Instance
	if inst.Scope == applications.ScopeGlobal {
		// A failed legacy install may have been persisted before container target
		// resolution completed. There is no container footprint to remove in that
		// case, and passing an empty name to LXD turns Retry into a permanent error.
		if inst.ContainerName == "" {
			return nil
		}
		// Deleting the container also drops its proxy device.
		if _, err := in.cli.run(ctx, applications.ContainerLaunchTimeout, "delete", "--force", inst.ContainerName); err != nil {
			if !isMissing(err, "") {
				return fmt.Errorf("delete app container %s: %w", inst.ContainerName, err)
			}
		}
		return nil
	}
	if err := in.cli.removeDevice(ctx, inst.ContainerName, inst.DeviceName); err != nil {
		return err
	}
	script, cleanup := in.catalog.UninstallScript(spec.Application.ID)
	name := spec.Application.ServiceName()
	if inst.FutrxAppBuild() != "" {
		// As in Stop, a pending update may declare a service of something else.
		name = inst.ServiceName
	}
	if inst.ContainerName == "" || (!cleanup && name == "" && spec.Application.Container == nil && inst.FutrxAppBuild() == "" && inst.ServiceName == "" && len(spec.Application.Skills) == 0 && !inst.ManagedSkills && inst.ContainerBuildVersion == "") {
		return nil
	}
	state, err := in.cli.state(ctx, inst.ContainerName)
	if err != nil {
		return err
	}
	if state == "missing" {
		// Project workspaces outlive their containers. Keep the instance
		// retryable while its recorded skills are inaccessible.
		if inst.ManagedSkills {
			return fmt.Errorf("restore project container %s to remove the skills for %s", inst.ContainerName, spec.Application.ID)
		}
		return nil
	}
	if state != "running" {
		return fmt.Errorf("start project container %s before uninstalling %s", inst.ContainerName, spec.Application.ID)
	}
	// Retry runs without explicit uninstall confirmation. Check ownership
	// before touching the service or invoking the application hook.
	if spec.RetryCleanup {
		if err := in.managed.reconcile(ctx, spec, "check"); err != nil {
			return err
		}
	}
	if err := in.futrxApps.remove(ctx, spec); err != nil {
		return err
	}
	if err := in.units.retire(ctx, spec); err != nil {
		return err
	}
	if name != "" {
		// A partial install may not have reached unit publication.
		if _, err := in.cli.exec(ctx, inst.ContainerName, nil, applications.ContainerControlTimeout,
			"sh", "-ec", `if [ -e "$1" ]; then systemctl disable --now "$2"; fi`, "disable-service", serviceUnitPath(name), name); err != nil {
			return fmt.Errorf("disable service %s: %w", name, err)
		}
	}
	if cleanup {
		if err := in.runProjectUninstallScript(ctx, spec, script); err != nil {
			return err
		}
	}
	if err := in.units.removeFiles(ctx, spec.Instance.ContainerName, name); err != nil {
		return err
	}
	if spec.RetryCleanup {
		return in.managed.reconcile(ctx, spec, "retry")
	}
	return in.managed.reconcile(ctx, spec, "uninstall")
}

// ensureHostTools installs what the application needs on the Remote host itself. It
// runs before anything touches the container: a guest install script that calls
// a host tool must not run until that tool is there.
func (in *Installer) ensureHostTools(ctx context.Context, spec service.InstallSpec) error {
	if len(spec.Application.HostTools) == 0 {
		return nil
	}
	if in.hostTools == nil {
		return fmt.Errorf("host tool installer unavailable")
	}
	if err := in.hostTools.Ensure(ctx, spec.Application.HostTools); err != nil {
		return fmt.Errorf("install host dependencies: %w", err)
	}
	return nil
}

// ensureContainer makes sure the target container exists and is running.
// Project containers are readied by the project service before Install is
// called, so this only launches dedicated global-app containers.
func (in *Installer) ensureContainer(ctx context.Context, spec service.InstallSpec) error {
	if spec.Instance.Scope != applications.ScopeGlobal {
		return nil
	}
	name := spec.Instance.ContainerName
	state, err := in.cli.state(ctx, name)
	if err != nil {
		return err
	}
	switch state {
	case "running":
		return nil
	case "missing":
		base := spec.Application.Base
		if base == "" {
			base = applications.DefaultContainerBase
		}
		if out, err := in.cli.run(ctx, applications.ContainerLaunchTimeout, "launch", base, name); err != nil {
			return fmt.Errorf("launch app container %s from %s: %w; output: %s", name, base, err, out)
		}
		return in.cli.waitNetwork(ctx, name)
	default: // stopped / frozen
		if out, err := in.cli.run(ctx, applications.ContainerLaunchTimeout, "start", name); err != nil {
			return fmt.Errorf("start app container %s: %w; output: %s", name, err, out)
		}
		return in.cli.waitNetwork(ctx, name)
	}
}

// runInstallScript pipes the catalog’s provisioning script to bash inside the
// container with the resolved environment. It can install packaged commands
// and run application hooks.
func (in *Installer) runInstallScript(ctx context.Context, spec service.InstallSpec) error {
	if spec.Application.Install == "" && spec.Application.Container == nil {
		return nil
	}
	script, ok := in.catalog.Script(spec.Application.ID)
	if !ok {
		return fmt.Errorf("no install script for application %q", spec.Application.ID)
	}
	out, err := in.cli.execStdin(corelxd.WithOutput(ctx, service.InstallOutput(ctx)), spec.Instance.ContainerName, scriptEnv(spec), applications.InstallExecTimeout,
		strings.NewReader(string(script)), "bash", "-s")
	if err != nil {
		return fmt.Errorf("install %s: %w; output: %s", spec.Application.ID, err, tail(service.RedactInstallText(ctx, out)))
	}
	return nil
}

// runProjectUninstallScript runs application and managed command cleanup.
func (in *Installer) runProjectUninstallScript(ctx context.Context, spec service.InstallSpec, script []byte) error {
	service.ReportInstallProgress(ctx, "cleanup", "Cleaning up the previous application attempt")
	out, err := in.cli.execStdin(corelxd.WithOutput(ctx, service.InstallOutput(ctx)), spec.Instance.ContainerName, scriptEnv(spec), applications.InstallExecTimeout,
		strings.NewReader(string(script)), "bash", "-s")
	if err != nil {
		return fmt.Errorf("uninstall %s: %w; output: %s", spec.Application.ID, err, tail(service.RedactInstallText(ctx, out)))
	}
	return nil
}

// healthCommand resolves the readiness probe for this installed port.
func healthCommand(spec service.InstallSpec) string {
	command := strings.TrimSpace(spec.Application.Healthcheck.Command)
	return strings.ReplaceAll(command, applications.InternalPortPlaceholder, strconv.Itoa(spec.Instance.InternalPort))
}

// awaitHealthy runs the application's readiness probe inside the container until it
// passes. An application that declares none is ready as soon as provisioning
// and service startup return; reporting one with a probe as running before its
// own check agrees would hand the user a port that answers nothing.
func (in *Installer) awaitHealthy(ctx context.Context, spec service.InstallSpec) error {
	command := healthCommand(spec)
	if command == "" {
		return nil
	}
	deadline := time.Now().Add(applications.HealthcheckWait)
	for {
		out, err := in.cli.exec(ctx, spec.Instance.ContainerName, scriptEnv(spec), applications.HealthcheckTimeout, "sh", "-c", command)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s did not become ready within %s: %w; output: %s",
				spec.Application.ID, applications.HealthcheckWait, err, tail(out))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// scriptEnv is the environment an application's own commands run in: its resolved
// install-time variables, plus the internal port the instance was given. The
// healthcheck gets the same one as the install script, since a probe that has
// to authenticate needs the password that script generated.
func scriptEnv(spec service.InstallSpec) map[string]string {
	env := make(map[string]string, len(spec.Instance.Env)+5)
	for k, v := range spec.Instance.Env {
		env[k] = v
	}
	// Manifest-owned values are supplied by Remote so an application-specific
	// provisioner never has to repeat them. Assign them after user inputs so an
	// env[] declaration cannot impersonate platform metadata.
	env["APP_APPLICATION_ID"] = spec.Application.ID
	env["APP_APPLICATION_NAME"] = spec.Application.Name
	env["APP_APPLICATION_VERSION"] = spec.Application.Version
	env["APP_SERVICE"] = spec.Application.ServiceName()
	env["APP_INTERNAL_PORT"] = strconv.Itoa(spec.Instance.InternalPort)
	return env
}

// FutrxAppPorts returns the ports in use in a container, including those of
// standalone FutrX apps that are not running.
func (in *Installer) FutrxAppPorts(ctx context.Context, container string) (map[int]bool, error) {
	out, err := in.futrxApps.run(ctx, container, "ports", nil, "ports")
	if err != nil {
		return nil, fmt.Errorf("list ports in %s: %w; output: %s", container, err, tail(out))
	}
	used := map[int]bool{}
	for _, field := range strings.Fields(out) {
		if port, err := strconv.Atoi(field); err == nil {
			used[port] = true
		}
	}
	return used, nil
}

// RestoreFutrxApp brings back the version the instance records, with the
// service that accompanies it, after a failed update to spec.Application.
func (in *Installer) RestoreFutrxApp(ctx context.Context, spec service.InstallSpec) (bool, error) {
	return in.futrxApps.restore(ctx, spec)
}

// FutrxAppLogs returns the newest journal lines of the app's server.
func (in *Installer) FutrxAppLogs(ctx context.Context, spec service.InstallSpec) (string, error) {
	out, err := in.futrxApps.run(ctx, spec.Instance.ContainerName, spec.Instance.ApplicationID, nil, "logs", strconv.Itoa(applications.FutrxAppLogLines))
	if err != nil {
		return "", fmt.Errorf("read the log of %s: %w; output: %s", spec.Instance.ApplicationID, err, tail(out))
	}
	return out, nil
}
