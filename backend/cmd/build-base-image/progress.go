package main

import (
	"fmt"
	"log"

	containerimage "github.com/futrx-com/remote.futrx.com/internal/features/container/service/image"
)

type logBuildProgressReporter struct {
	logger *log.Logger
}

func newLogBuildProgressReporter(logger *log.Logger) logBuildProgressReporter {
	return logBuildProgressReporter{logger: logger}
}

func (r logBuildProgressReporter) ReportImageBuildProgress(progress containerimage.Progress) {
	label := fmt.Sprintf("[%d/%d] %s", progress.Stage, progress.StageCount, progress.Description)
	switch progress.State {
	case containerimage.ProgressStarted:
		r.logger.Printf("%s...", label)
	case containerimage.ProgressRunning:
		r.logger.Printf("%s still running (%s elapsed)", label, progress.Elapsed)
	case containerimage.ProgressSucceeded:
		r.logger.Printf("%s finished in %s", label, progress.Elapsed)
	case containerimage.ProgressFailed:
		r.logger.Printf("%s failed after %s", label, progress.Elapsed)
	}
}
