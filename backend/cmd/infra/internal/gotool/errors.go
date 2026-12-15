package gotool

import "errors"

var (
	// ErrUnsupportedArchitecture means Go publishes no Linux toolchain for
	// the host's CPU architecture.
	ErrUnsupportedArchitecture = errors.New("unsupported CPU architecture for Go")
	// ErrDownloadFailed means no source served a valid archive of the
	// requested Go release.
	ErrDownloadFailed = errors.New("could not download Go")
	// ErrMissingVersion means a versions.env does not pin GO_VERSION.
	ErrMissingVersion = errors.New("version manifest is missing GO_VERSION")
)

// errInvalidArchive means a download completed but is not a readable
// .tar.gz archive.
var errInvalidArchive = errors.New("invalid Go archive")
