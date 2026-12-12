package service

import (
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// Option configures optional Service collaborators without widening New's
// required argument list.
type Option func(*Service)

// WithAudit attaches the audit recorder. Project mutations, container
// lifecycle transitions, membership edits, and secret reads are recorded
// through it; a nil recorder keeps the service silent.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(s *Service) { s.audit = coreaudit.RecorderOrNop(recorder) }
}

// auditTargetID labels a project the caller named but whose metadata was not
// (or could not be) loaded.
func auditTargetID(id project.ID) coreaudit.Target {
	return coreaudit.Target{Type: coreaudit.TargetProject, ID: string(id)}
}

// auditProjectTarget labels a project by the id the caller asked for, adding
// whatever name could still be resolved. The name is captured at write time so
// a deleted or renamed project stays identifiable in the trail.
func auditProjectTarget(id project.ID, m project.Meta) coreaudit.Target {
	return coreaudit.Target{Type: coreaudit.TargetProject, ID: string(id), Name: m.Name}
}
