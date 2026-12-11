// Package applications is a compatibility shim. It exists only for
// futrx-com/remote-applications' marketplace validator (tools/marketplace),
// which generates a program that loads a catalog through NewRegistry from this
// import path. The catalog itself lives in the applications feature; this
// package is removed once that tool validates through a public API.
package applications

import (
	"io/fs"

	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// Registry is the applications feature's catalog, under the name the
// marketplace validator uses.
type Registry = applicationsservice.Catalog

// NewRegistry loads and validates every applications/<id>/application.json in
// catalog, plus every package stored in packages when it is non-nil. The
// marketplace validator passes nil.
func NewRegistry(catalog fs.FS, packages applicationsservice.PackageFiles) (*Registry, error) {
	return applicationsservice.NewCatalog(catalog, packages)
}
