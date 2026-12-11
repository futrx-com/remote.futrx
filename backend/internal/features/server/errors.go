package server

import "errors"

var (
	// ErrAdminRequired means a caller who is not an administrator asked to
	// read the update status, check for, read about, or apply an update.
	ErrAdminRequired = errors.New("admin only")
	// ErrUpdateInProgress means an update was requested while another run
	// is still alive.
	ErrUpdateInProgress = errors.New("an update is already running")
	// ErrNoReleaseTag means the newest release was requested but origin has
	// no release-shaped tag.
	ErrNoReleaseTag = errors.New("no release tags found on origin")
	// ErrUnknownTag means the requested tag does not exist on origin.
	ErrUnknownTag = errors.New("tag does not exist on origin")
	// ErrInvalidReleaseTag means a tag is not a numeric release tag such as
	// "0.25.1" or "v0.2".
	ErrInvalidReleaseTag = errors.New("invalid release tag")
	// ErrNoRun means no update run has been recorded yet.
	ErrNoRun = errors.New("no update run recorded")
	// ErrInvalidInstallationID means the stored installation ID is not
	// InstallationIDLength lowercase hexadecimal characters. The store
	// replaces it with a new one.
	ErrInvalidInstallationID = errors.New("invalid installation identity")
	// ErrTelemetryRedirect means the version collector answered with a
	// redirect, which the telemetry client never follows.
	ErrTelemetryRedirect = errors.New("version telemetry redirect rejected")
)
