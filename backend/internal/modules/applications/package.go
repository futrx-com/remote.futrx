package applications

import "io"

// Package is the on-disk metadata record for a catalog package. The server
// stores the extracted files separately from this record and from installed
// instances. Keep the JSON tags compatible with existing records. PackageView
// adds the current installation and upgrade status for the API.
type Package struct {
	Private bool   `json:"private,omitempty"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	// Scopes lists where the release can be installed. Adding a package to the
	// server catalog does not install an instance.
	Scopes []Scope `json:"scopes,omitempty"`
	// Filename is a display label. The manifest supplies the package ID.
	Filename string `json:"filename,omitempty"`
	// Size and SHA256 identify the original archive. UploadedAt and UploadedBy
	// retain their historical JSON names for stored metadata and API clients.
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	UploadedAt int64  `json:"uploadedAt"`
	UploadedBy string `json:"uploadedBy,omitempty"`
}

// BinaryRelease describes the executables in one architecture-specific archive.
// Private uploads derive this layout locally.
type BinaryRelease struct {
	Target string
	Size   int64
	Host   bool
	// FutrxApp reports the packaged FutrX app server at bin/futrx-app.
	FutrxApp bool `json:",omitempty"`
	Commands []string
}

// PackageUpload carries an archive to the package store. Runtime callers
// supply either signed release metadata or reserved IDs for private uploads.
// Development
// fixtures can supply source archives.
type PackageUpload struct {
	// A non-nil set identifies an admin upload. Only the server populates
	// these reserved IDs from its verified marketplace catalog.
	PrivateReserved map[string]bool
	// Release identity, upgrade history and executable layout from the
	// catalog.
	ReleaseID, ReleaseVersion string
	Predecessors              []string
	Binary                    *BinaryRelease
	// Filename labels the archive in the stored record.
	Filename       string
	Archive        io.Reader
	ContentLength  int64 // Optional download size for disk-space preflight.
	ExpectedSHA256 string
	// Actor identifies the administrator or migration that added the release.
	Actor string
}

// PackageMutation reports the stored package and whether it replaced a
// previous copy. The store determines this while holding the writer lock.
type PackageMutation struct {
	Package
	Replaced bool
}
