package storage

// Feature data on disk is readable only by the service: settings, ledgers,
// and credentials alike.
const (
	DirMode  = 0o700
	FileMode = 0o600
)
