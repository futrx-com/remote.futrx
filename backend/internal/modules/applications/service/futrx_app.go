package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// FutrxAppHost is the optional installer capability behind packaged FutrX
// apps: what already uses a port in the container, and the app's own journal.
type FutrxAppHost interface {
	FutrxAppPorts(ctx context.Context, container string) (map[int]bool, error)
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
}

// assign gives the copy an address and records it before anything uses it. A
// declared address is used as is. Otherwise the copy keeps the one it has, or
// gets a free one.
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
	inst.FutrxApp = &address
	return f.inventory.store.Put(ctx, *inst)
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

// logs returns the newest journal lines of the copy's FutrX app.
func (f *futrxApps) logs(ctx context.Context, id string) (string, error) {
	inst, application, err := f.inventory.load(ctx, id)
	if err != nil {
		return "", err
	}
	host, ok := f.installer.(FutrxAppHost)
	if !ok || inst.FutrxApp == nil || inst.ContainerName == "" {
		return "", fmt.Errorf("%w: %s has no FutrX app", applications.ErrNotSupported, application.ID)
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
