package service

import (
	"context"
	"fmt"
	"log"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// inventory reads and records installed copies against the catalog: it loads
// an instance with its application, records status changes, and projects
// instances to API-safe views. Every part of the service shares one, and with
// it the per-instance locks that serialize lifecycle work.
type inventory struct {
	registry Registry
	store    Store
	now      Clock
	locks    instanceLockSet
}

// load returns an instance and the catalog entry it was installed from.
func (v *inventory) load(ctx context.Context, id string) (applications.Instance, Application, error) {
	inst, ok, err := v.store.Get(ctx, id)
	if err != nil {
		return applications.Instance{}, Application{}, err
	}
	if !ok {
		return applications.Instance{}, Application{}, applications.ErrNotFound
	}
	application, ok := v.registry.Get(inst.ApplicationID)
	if !ok {
		return applications.Instance{}, Application{}, applications.ErrUnknownApplication
	}
	return inst, application, nil
}

// saveStatus stamps status/error/updatedAt on an instance and persists it.
func (v *inventory) saveStatus(ctx context.Context, inst *applications.Instance, status applications.InstanceStatus, errMsg string) error {
	inst.Status = status
	application, _ := v.registry.Get(inst.ApplicationID)
	protected := installLog{}
	protected.protect(application, inst.Env)
	inst.Error = protected.redactInstanceError(errMsg)
	inst.UpdatedAt = v.now()
	return v.store.Put(ctx, *inst)
}

// view projects an Instance to an API-safe View (secret env redacted).
func (v *inventory) view(inst applications.Instance) View {
	application, _ := v.registry.Get(inst.ApplicationID)
	// Old records may predate the write-side bound. Never make an applications
	// page carry an arbitrarily large command dump just because one is still on
	// disk. Redact before bounding so a cut cannot expose part of a secret.
	protected := installLog{}
	protected.protect(application, inst.Env)
	inst.Error = protected.redactInstanceError(inst.Error)
	pub := map[string]string{}
	for _, variable := range application.Env {
		if !variable.Secret {
			if value, ok := inst.Env[variable.Key]; ok {
				pub[variable.Key] = value
			}
		}
	}
	safe := inst
	safe.Env = nil // never leak secrets through the Instance blob
	return View{Instance: safe, EnvPublic: pub}
}

// views projects every instance with view.
func (v *inventory) views(insts []applications.Instance) []View {
	out := make([]View, 0, len(insts))
	for _, in := range insts {
		out = append(out, v.view(in))
	}
	return out
}

// instanceOfApplication returns the instance of an application in the given scope
// (globally, or within the given project), if there is one.
func (v *inventory) instanceOfApplication(ctx context.Context, scope applications.Scope, projectID, applicationID string) (applications.Instance, bool, error) {
	var (
		list []applications.Instance
		err  error
	)
	if scope == applications.ScopeGlobal {
		list, err = v.store.ListGlobal(ctx)
	} else {
		list, err = v.store.ListProject(ctx, projectID)
	}
	if err != nil {
		return applications.Instance{}, false, err
	}
	for _, in := range list {
		if in.ApplicationID == applicationID {
			return in, true, nil
		}
	}
	return applications.Instance{}, false, nil
}

// reservedPorts is the set of host ports already claimed by other instances.
// Every exposed instance binds on the host, so the conflict domain is the
// whole server regardless of the new instance's scope.
func (v *inventory) reservedPorts(ctx context.Context) (map[int]bool, error) {
	taken := map[int]bool{}
	all, err := v.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	for _, in := range all {
		if in.ExternalPort > 0 {
			taken[in.ExternalPort] = true
		}
	}
	return taken, nil
}

// installsByApplication groups every installed instance by the application it came from.
func (v *inventory) installsByApplication(ctx context.Context) (map[string][]PackageInstall, error) {
	instances, err := v.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	byApplication := map[string][]PackageInstall{}
	for _, inst := range instances {
		byApplication[inst.ApplicationID] = append(byApplication[inst.ApplicationID], PackageInstall{
			ApplicationVersion: inst.ApplicationVersion,
			InstanceID:         inst.ID,
			Name:               inst.Name,
			Scope:              inst.Scope,
			ProjectID:          inst.ProjectID,
			Status:             inst.Status,
		})
	}
	return byApplication, nil
}

// installsOf lists the installed copies of one application.
func (v *inventory) installsOf(ctx context.Context, applicationID string) ([]PackageInstall, error) {
	byApplication, err := v.installsByApplication(ctx)
	if err != nil {
		return nil, err
	}
	return byApplication[applicationID], nil
}

// declaredEnv keeps the stored values of the variables the application still
// declares.
func declaredEnv(application Application, stored map[string]string) map[string]string {
	declared := make(map[string]string, len(application.Env))
	for _, variable := range application.Env {
		if value, ok := stored[variable.Key]; ok {
			declared[variable.Key] = value
		}
	}
	return declared
}

// boundedInstanceError keeps a prefix and a tail of a message longer than
// applications.MaxInstanceErrorRunes around a marker saying how much was cut.
func boundedInstanceError(message string) string {
	runes := []rune(message)
	if len(runes) <= applications.MaxInstanceErrorRunes {
		return message
	}
	const (
		prefixRunes = 1200
		markerRoom  = 64
	)
	tailRunes := applications.MaxInstanceErrorRunes - prefixRunes - markerRoom
	omitted := len(runes) - prefixRunes - tailRunes
	marker := []rune(fmt.Sprintf("\n… %d characters omitted …\n", omitted))
	return string(runes[:prefixRunes]) + string(marker) + string(runes[len(runes)-tailRunes:])
}

// unrecordedServices names, by application and copy, the service of each copy
// that was installed before copies recorded it. Only the manifest it was installed
// from knows the name, so read it before a package replaces that manifest.
func (v *inventory) unrecordedServices(ctx context.Context) map[string]map[string]string {
	instances, err := v.store.ListAll(ctx)
	if err != nil {
		log.Printf("applications: list installed services: %v", err)
		return nil
	}
	services := map[string]map[string]string{}
	for _, inst := range instances {
		if inst.ServiceName != "" {
			continue
		}
		application, ok := v.registry.Get(inst.ApplicationID)
		if ok && application.Version == inst.ApplicationVersion && application.ServiceName() != "" {
			if services[application.ID] == nil {
				services[application.ID] = map[string]string{}
			}
			services[application.ID][inst.ID] = application.ServiceName()
		}
	}
	return services
}

// recordServices keeps those names for the copies of one application, so that
// their next upgrade or removal can retire a service the new release dropped.
func (v *inventory) recordServices(ctx context.Context, applicationID string, services map[string]string) {
	for id, name := range services {
		if err := v.recordService(ctx, applicationID, id, name); err != nil {
			log.Printf("applications: record the service of %s: %v", id, err)
		}
	}
}

// recordService names the service of one copy that has none recorded yet.
func (v *inventory) recordService(ctx context.Context, applicationID, id, name string) error {
	unlock := v.locks.lock(id)
	defer unlock()
	inst, found, err := v.store.Get(ctx, id)
	if err != nil || !found || inst.ApplicationID != applicationID || inst.ServiceName != "" {
		return err
	}
	inst.ServiceName = name
	return v.store.Put(ctx, inst)
}
