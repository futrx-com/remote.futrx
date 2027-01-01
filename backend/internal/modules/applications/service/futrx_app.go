package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// FutrxAppHost is the optional installer capability behind packaged FutrX
// apps: what already uses a port in the container, putting back the version an
// instance records after a failed update, and the app's own journal.
type FutrxAppHost interface {
	FutrxAppPorts(ctx context.Context, container string) (map[int]bool, error)
	// RestoreFutrxApp reports false when that version is not in the container.
	RestoreFutrxApp(ctx context.Context, spec InstallSpec) (bool, error)
	FutrxAppLogs(ctx context.Context, spec InstallSpec) (string, error)
}

// LaunchURL builds the address of an application origin from a project slug
// and a subdomain. It is empty when the two do not form one.
type LaunchURL func(projectSlug, subdomain string) string

// futrxApps gives installed FutrX apps their addresses, and tells who can open
// them where.
type futrxApps struct {
	inventory *inventory
	installer Installer
	projects  ProjectContainers
	targets   *webTargets
	access    *webAccess
	launchURL LaunchURL
	// addresses serializes choosing an address and recording it.
	addresses sync.Mutex
	// updating holds the new address of each installed copy whose update is
	// under way. The record keeps the address that works until it succeeds.
	updating map[string]applications.FutrxAppInstance
}

// assign gives the copy an address and claims it before anything uses it. A
// declared address is used as is. Otherwise the copy keeps the one it has, or
// gets a free one. The caller calls release once the outcome is recorded.
func (f *futrxApps) assign(ctx context.Context, inst *applications.Instance, application Application) error {
	declared := application.FutrxApp
	if declared == nil {
		return nil
	}
	f.addresses.Lock()
	defer f.addresses.Unlock()

	labels, ports, err := f.taken(ctx, *inst, application)
	if err != nil {
		return err
	}
	var address applications.FutrxAppInstance
	if inst.FutrxApp != nil {
		address = *inst.FutrxApp
	}
	room := applications.MaxWebLabelBytes - len("--") - len(inst.ContainerName)
	switch {
	case declared.Subdomain != "":
		address.Subdomain = declared.Subdomain
	case address.Subdomain == "":
		address.Subdomain = freeFutrxAppLabel(application.ID, room, labels)
	}
	if address.Subdomain == "" || len(address.Subdomain) > room {
		return fmt.Errorf("%w: the project name leaves no room for subdomain %q", applications.ErrFutrxAppAddress, address.Subdomain)
	}
	if labels[address.Subdomain] {
		return fmt.Errorf("%w: another application in this project uses subdomain %q", applications.ErrFutrxAppAddress, address.Subdomain)
	}
	switch {
	case declared.Port != 0:
		address.Port = declared.Port
	case address.Port == 0:
		if address.Port, err = f.freePort(ctx, inst.ContainerName, ports); err != nil {
			return err
		}
	}
	if ports[address.Port] {
		return fmt.Errorf("%w: another application in this project uses port %d", applications.ErrFutrxAppAddress, address.Port)
	}
	if inst.FutrxApp != nil && *inst.FutrxApp == address {
		return nil
	}
	if inst.FutrxAppBuild() != "" {
		if f.updating == nil {
			f.updating = map[string]applications.FutrxAppInstance{}
		}
		f.updating[inst.ID] = address
		inst.FutrxApp = &address
		return nil
	}
	inst.FutrxApp = &address
	return f.inventory.store.Put(ctx, *inst)
}

// release gives up an address that assign claimed for an update.
func (f *futrxApps) release(instanceID string) {
	f.addresses.Lock()
	defer f.addresses.Unlock()
	delete(f.updating, instanceID)
}

// keepPrevious answers a failed update of inst to application. It gives the
// copy the address it had before again and has the container run the installed
// version. When that version runs, the copy also gets its inputs back and the
// returned error is an ErrFutrxAppRestored.
func (f *futrxApps) keepPrevious(ctx context.Context, application Application, inst *applications.Instance, before applications.Instance, failure error) error {
	inst.FutrxApp = before.FutrxApp
	host, ok := f.installer.(FutrxAppHost)
	if !ok || ctx.Err() != nil || inst.FutrxAppBuild() == "" || inst.ContainerName == "" {
		return failure
	}
	restored, err := host.RestoreFutrxApp(ctx, InstallSpec{Application: application, Instance: *inst})
	switch {
	case err != nil:
		// Not wrapped: failure may claim that the previous version runs.
		return fmt.Errorf("%v; %w", failure, err)
	case !restored && errors.Is(failure, applications.ErrFutrxAppRestored):
		// What runs again is a version this record does not know, left by an
		// interrupted update. Do not claim it is the recorded one.
		return fmt.Errorf("the installed version is not the recorded one: %v", failure)
	case !restored:
		return failure
	}
	inst.Env = before.Env
	if errors.Is(failure, applications.ErrFutrxAppRestored) {
		return failure
	}
	return fmt.Errorf("%w: %w", applications.ErrFutrxAppRestored, failure)
}

// taken collects the subdomains and ports the project's other copies hold,
// running or not, and the ports of this application's own service.
func (f *futrxApps) taken(ctx context.Context, inst applications.Instance, application Application) (map[string]bool, map[int]bool, error) {
	instances, err := f.inventory.store.ListProject(ctx, inst.ProjectID)
	if err != nil {
		return nil, nil, err
	}
	labels, ports := map[string]bool{}, map[int]bool{}
	service := func(app Application) {
		ports[app.Port.Internal] = true
		if app.Socket != nil {
			ports[app.Socket.Port] = true
		}
	}
	service(application)
	for _, other := range instances {
		if other.ID == inst.ID {
			continue
		}
		ports[other.InternalPort] = true
		if other.FutrxApp != nil {
			labels[other.FutrxApp.Subdomain], ports[other.FutrxApp.Port] = true, true
		}
		if next, ok := f.updating[other.ID]; ok {
			labels[next.Subdomain], ports[next.Port] = true, true
		}
		if app, ok := f.inventory.registry.Get(other.ApplicationID); ok {
			service(app)
			if app.Web != nil {
				labels[app.Web.Subdomain], ports[app.Web.Port] = true, true
			}
		}
	}
	// Zero stands for "no port" in the records above.
	delete(ports, 0)
	return labels, ports, nil
}

// freePort returns the first port that no copy holds and nothing in the
// container uses.
func (f *futrxApps) freePort(ctx context.Context, container string, taken map[int]bool) (int, error) {
	used := map[int]bool{}
	if host, ok := f.installer.(FutrxAppHost); ok {
		var err error
		if used, err = host.FutrxAppPorts(ctx, container); err != nil {
			return 0, fmt.Errorf("find a free port: %w", err)
		}
	}
	for port := applications.FutrxAppFirstPort; port <= applications.FutrxAppLastPort; port++ {
		if !taken[port] && !used[port] {
			return port, nil
		}
	}
	return 0, fmt.Errorf("%w: no free port in this project", applications.ErrFutrxAppAddress)
}

// withLaunchURLs adds the final address of every running FutrX app the caller
// may open. An address that cannot be worked out is left out: the copy is
// still listed, without an Open app action.
func (f *futrxApps) withLaunchURLs(ctx context.Context, views ...View) []View {
	for i, view := range views {
		if f.launchURL == nil || f.projects == nil || view.FutrxAppBuild() == "" {
			continue
		}
		target, ok := f.targets.of(view.Instance)
		if !ok || f.access.check(ctx, view.Instance) != nil {
			continue
		}
		if slug, err := f.projects.ContainerName(ctx, view.ProjectID); err == nil {
			views[i].LaunchURL = f.launchURL(slug, target.Subdomain)
		}
	}
	return views
}

// usesPort reports whether an installed FutrX app holds port in any project.
// It answers yes when the copies cannot be read.
func (f *futrxApps) usesPort(ctx context.Context, port int) bool {
	instances, err := f.inventory.store.ListAll(ctx)
	if err != nil {
		return true
	}
	for _, inst := range instances {
		if inst.FutrxApp != nil && inst.FutrxApp.Port == port {
			return true
		}
	}
	return false
}

// authorizePort checks the caller against the applications that answer on port
// in a project. A port without one is open to everyone in the project.
func (f *futrxApps) authorizePort(ctx context.Context, projectID string, port int) error {
	instances, err := f.inventory.store.ListProject(ctx, projectID)
	if err != nil {
		return err
	}
	for _, inst := range instances {
		target, open := f.targets.of(inst)
		if (open && target.Port == port) || (inst.FutrxApp != nil && inst.FutrxApp.Port == port) {
			if err := f.access.check(ctx, inst); err != nil {
				return err
			}
		}
	}
	return nil
}

// logs returns the newest journal lines of the copy's FutrX app to a caller
// who may open it.
func (f *futrxApps) logs(ctx context.Context, id string) (string, error) {
	inst, application, err := f.inventory.load(ctx, id)
	if err != nil {
		return "", err
	}
	host, ok := f.installer.(FutrxAppHost)
	if !ok || inst.FutrxApp == nil || inst.ContainerName == "" {
		return "", fmt.Errorf("%w: %s has no FutrX app", applications.ErrNotSupported, application.ID)
	}
	if err := f.access.check(ctx, inst); err != nil {
		return "", classifyAccessError(err)
	}
	return host.FutrxAppLogs(ctx, InstallSpec{Application: application, Instance: inst})
}

// futrxAppLabel turns an application ID into a DNS label of at most room bytes.
func futrxAppLabel(id string, room int) string {
	parts := strings.FieldsFunc(id, func(r rune) bool { return r == '-' })
	label := strings.Join(parts, "-")
	if len(label) > room {
		label = label[:max(room, 0)]
	}
	return strings.Trim(label, "-")
}

// freeFutrxAppLabel numbers the label when another copy already has it.
func freeFutrxAppLabel(id string, room int, taken map[string]bool) string {
	label := futrxAppLabel(id, room)
	for n := 2; taken[label]; n++ {
		suffix := "-" + strconv.Itoa(n)
		label = futrxAppLabel(id, room-len(suffix)) + suffix
	}
	return label
}
