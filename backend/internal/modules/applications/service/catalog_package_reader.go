package service

import (
	"io/fs"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
)

// CatalogPackageReader validates staged packages before publication. The
// runtime catalog also requires a binary receipt when reloading the store.
type CatalogPackageReader struct{}

var _ storage.PackageReader = CatalogPackageReader{}

// ReadManifest reads the application.json at name in fsys, bounded to
// applications.MaxManifestBytes.
func (CatalogPackageReader) ReadManifest(fsys fs.FS, name string) ([]byte, error) {
	return ReadApplicationManifest(fsys, name)
}

// Describe validates the staged tree and returns its manifest identity,
// display name and scopes.
func (CatalogPackageReader) Describe(catalog fs.FS, id string) (applications.Package, error) {
	application, err := LoadApplication(catalog, id)
	if err != nil {
		return applications.Package{}, err
	}
	return applications.Package{
		ID:      id,
		Name:    application.Name,
		Version: application.Version,
		Scopes:  application.Scopes,
	}, nil
}
