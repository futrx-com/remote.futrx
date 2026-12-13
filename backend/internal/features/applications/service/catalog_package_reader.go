package service

import (
	"io/fs"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
)

// CatalogPackageReader reads an uploaded package with the catalog's own
// manifest reader and loader. OpenCatalog gives it to the package store, and
// tests that build a store over a directory pass it too.
type CatalogPackageReader struct{}

var _ storage.PackageReader = CatalogPackageReader{}

// ReadManifest reads the application.json at name in fsys, bounded to
// applications.MaxManifestBytes.
func (CatalogPackageReader) ReadManifest(fsys fs.FS, name string) ([]byte, error) {
	return ReadApplicationManifest(fsys, name)
}

// Describe loads applications/<id> in catalog the way the catalog loads a
// built-in application and returns what its application.json declares.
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
