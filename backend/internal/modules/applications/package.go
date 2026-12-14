package applications

import "io"

// Package is one uploaded application package: a ZIP holding exactly what an
// applications/<id>/ directory holds — application.json, an optional install.sh, an
// optional ui/, an optional backend/. Uploading one adds a catalog entry that
// installs, runs and renders like any entry the server was built with.
//
// A package is stored outside the binary, in the server's state directory, so
// updating Remote replaces the program and leaves uploaded applications, their
// installed instances and their settings exactly where they were.
//
// Every field below is part of that stored record: this struct is what the
// metadata file on disk holds, which is why what the API reports is a separate
// type. Changing a tag here migrates stored metadata, and adding a field to
// PackageView cannot.
type Package struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	// Scopes are the scopes the packaged application declares. Uploading a package
	// adds it to a server-wide catalog, which is not the same as making it
	// installable everywhere: a project-only app is listed for every admin and
	// installable only inside a project. Carrying the scopes here is what lets
	// the management list say so instead of implying otherwise.
	Scopes []Scope `json:"scopes,omitempty"`
	// Filename is the name of the uploaded archive, kept for recognition only.
	Filename string `json:"filename,omitempty"`
	// Size and SHA256 describe the uploaded archive, so an operator can tell
	// two uploads of the same id apart.
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	UploadedAt int64  `json:"uploadedAt"`
	UploadedBy string `json:"uploadedBy,omitempty"`
}

// BinaryRelease describes the executables in one architecture-specific archive.
// Only the verified snapshot client supplies this metadata.
type BinaryRelease struct {
	Target   string
	Size     int64
	Host     bool
	Commands []string
}

// PackageUpload is one archive submitted for installation into the catalog.
type PackageUpload struct {
	// Set by ApplyMarketplace from the verified release index.
	ReleaseID, ReleaseVersion string
	Predecessors              []string
	Binary                    *BinaryRelease
	// Filename is the client's name for the archive. It is recorded, never
	// used to derive the application id: the id comes from application.json.
	Filename       string
	Archive        io.Reader
	ContentLength  int64 // Optional download size for disk-space preflight.
	ExpectedSHA256 string
	// Actor is the email of the administrator who uploaded it.
	Actor string
}

// PackageMutation is the atomic result of writing one uploaded package.
// Replaced distinguishes a first addition from replacing an existing package
// without a racy list-before-write check in the service layer.
type PackageMutation struct {
	Package
	Replaced bool
}
