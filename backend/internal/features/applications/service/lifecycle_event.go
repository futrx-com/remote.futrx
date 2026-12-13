package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// lifecycleEvents publishes successful catalog and installed-copy
// transitions. Without a publisher it does nothing.
type lifecycleEvents struct {
	publisher ApplicationLifecyclePublisher
}

// added reports a new catalog entry.
func (e *lifecycleEvents) added(ctx context.Context, applicationID string) {
	if e.publisher != nil {
		e.publisher.PublishApplicationAdded(ctx, applicationID)
	}
}

// updated reports a replaced catalog entry.
func (e *lifecycleEvents) updated(ctx context.Context, applicationID string) {
	if e.publisher != nil {
		e.publisher.PublishApplicationUpdated(ctx, applicationID)
	}
}

// deleted reports a removed catalog entry.
func (e *lifecycleEvents) deleted(ctx context.Context, applicationID string) {
	if e.publisher != nil {
		e.publisher.PublishApplicationDeleted(ctx, applicationID)
	}
}

// installed reports a new installed copy.
func (e *lifecycleEvents) installed(ctx context.Context, instance applications.Instance) {
	if e.publisher != nil {
		e.publisher.PublishApplicationInstalled(
			ctx,
			instance.ApplicationID,
			instance.ID,
			string(instance.Scope),
			instance.ProjectID,
		)
	}
}

// uninstalled reports a removed installed copy.
func (e *lifecycleEvents) uninstalled(ctx context.Context, instance applications.Instance) {
	if e.publisher != nil {
		e.publisher.PublishApplicationUninstalled(
			ctx,
			instance.ApplicationID,
			instance.ID,
			string(instance.Scope),
			instance.ProjectID,
		)
	}
}

// transition reports an installed copy that started or stopped. A
// transition to the status it already had is not reported.
func (e *lifecycleEvents) transition(
	ctx context.Context,
	instance applications.Instance,
	previous, target applications.InstanceStatus,
) {
	if e.publisher == nil || previous == target {
		return
	}
	arguments := []string{
		instance.ApplicationID,
		instance.ID,
		string(instance.Scope),
		instance.ProjectID,
	}
	switch target {
	case applications.StatusRunning:
		e.publisher.PublishApplicationStarted(ctx, arguments[0], arguments[1], arguments[2], arguments[3])
	case applications.StatusStopped:
		e.publisher.PublishApplicationStopped(ctx, arguments[0], arguments[1], arguments[2], arguments[3])
	}
}
