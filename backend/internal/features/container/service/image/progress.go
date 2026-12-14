package image

import "time"

// ProgressState is where one base-image build stage is.
type ProgressState uint8

// Progress describes one observable transition in the base-image workflow.
// Delivery adapters decide how, or whether, to present it to a user.
type Progress struct {
	Stage       int
	StageCount  int
	Description string
	State       ProgressState
	Elapsed     time.Duration
}

// ProgressReporter receives the base-image workflow's progress.
type ProgressReporter interface {
	ReportImageBuildProgress(Progress)
}
