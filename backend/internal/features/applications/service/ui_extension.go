package service

import (
	"context"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// UIExtension pairs an installed application UI with the scopes where it applies.
type UIExtension struct {
	Application Application `json:"application"`
	Global      bool        `json:"global"`
	ProjectIDs  []string    `json:"projectIds,omitempty"`
	// Backends are the running instances of this application whose backend the
	// extension may call. An application installed both globally and in a project
	// has one backend process per install, so an extension addresses an
	// instance, not an application.
	Backends []BackendInstance `json:"backends,omitempty"`
}

// uiExtensionAccumulator owns the union and stable-order invariants while the
// service remains responsible for loading instances from their scopes.
type uiExtensionAccumulator struct {
	registry      Registry
	byApplication map[string]*UIExtension
	order         []string
	// allow, when set, decides whether the requesting user may use an instance
	// of an application; an instance it refuses contributes nothing.
	allow func(Application, applications.Instance) bool
}

// uiExtensions returns running extensions installed globally or in one of
// the given projects. The caller supplies that visibility boundary; allow, if
// set, further omits instances the requesting user may not use.
func uiExtensions(ctx context.Context, registry Registry, store Store, projectIDs []string, allow func(Application, applications.Instance) bool) ([]UIExtension, error) {
	accumulator := newUIExtensionAccumulator(registry)
	accumulator.allow = allow

	globals, err := store.ListGlobal(ctx)
	if err != nil {
		return nil, err
	}
	accumulator.addAll(globals, "")

	for _, projectID := range projectIDs {
		instances, err := store.ListProject(ctx, projectID)
		if err != nil {
			return nil, err
		}
		accumulator.addAll(instances, projectID)
	}
	return accumulator.extensions(), nil
}

// newUIExtensionAccumulator returns an empty accumulator over registry.
func newUIExtensionAccumulator(registry Registry) *uiExtensionAccumulator {
	return &uiExtensionAccumulator{
		registry:      registry,
		byApplication: make(map[string]*UIExtension),
	}
}

// addAll adds every instance, as installed in projectID ("" for global).
func (a *uiExtensionAccumulator) addAll(instances []applications.Instance, projectID string) {
	for _, instance := range instances {
		a.add(instance, projectID)
	}
}

// add adds a running instance whose application ships a UI.
func (a *uiExtensionAccumulator) add(instance applications.Instance, projectID string) {
	if instance.Status != applications.StatusRunning {
		return
	}
	application, ok := a.registry.Get(instance.ApplicationID)
	if !ok || application.UI == nil {
		return
	}
	if a.allow != nil && !a.allow(application, instance) {
		return
	}
	extension, exists := a.byApplication[instance.ApplicationID]
	if !exists {
		extension = &UIExtension{Application: application}
		a.byApplication[instance.ApplicationID] = extension
		a.order = append(a.order, instance.ApplicationID)
	}
	a.addBackend(extension, application, instance)
	if projectID == "" {
		extension.Global = true
		return
	}
	if !slices.Contains(extension.ProjectIDs, projectID) {
		extension.ProjectIDs = append(extension.ProjectIDs, projectID)
	}
}

// addBackend records the instance an extension should address for a backend
// call. The same instance can be reached through both the global list and a
// project list, so the entry is deduplicated by instance id.
func (a *uiExtensionAccumulator) addBackend(extension *UIExtension, application Application, instance applications.Instance) {
	if application.Backend == nil {
		return
	}
	for _, existing := range extension.Backends {
		if existing.InstanceID == instance.ID {
			return
		}
	}
	extension.Backends = append(extension.Backends, BackendInstance{
		InstanceID: instance.ID,
		Scope:      instance.Scope,
		ProjectID:  instance.ProjectID,
	})
}

// extensions returns the extensions in the order they were first seen.
func (a *uiExtensionAccumulator) extensions() []UIExtension {
	extensions := make([]UIExtension, 0, len(a.order))
	for _, applicationID := range a.order {
		extensions = append(extensions, *a.byApplication[applicationID])
	}
	return extensions
}
