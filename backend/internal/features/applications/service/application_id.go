package service

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// applicationIDPattern is what an application id may look like. It is
// deliberately narrower than a filename: the id becomes a directory name, a
// URL path segment, a Go build directory and a container-facing identifier,
// so anything needing escaping anywhere is refused once, here.
var applicationIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ValidApplicationID reports whether id can name an application: lowercase
// letters, digits and dashes, starting with a letter or digit.
func ValidApplicationID(id string) bool {
	return applicationIDPattern.MatchString(id)
}

// PackageID reads the id an uploaded package's application.json claims. It
// comes from the manifest and nowhere else: deriving it from the uploaded
// filename would let the same package install under two ids depending on what
// the browser called the file.
func PackageID(manifest []byte) (string, error) {
	var claimed struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(manifest, &claimed); err != nil {
		return "", fmt.Errorf("%w: application.json is not valid JSON (%s)", applications.ErrPackageInvalid, err)
	}
	id := strings.TrimSpace(claimed.ID)
	if id == "" {
		return "", fmt.Errorf(
			`%w: application.json must set "id" — it is the application's permanent identity`,
			applications.ErrPackageInvalid)
	}
	if !ValidApplicationID(id) {
		return "", fmt.Errorf(
			"%w: id %q must be lowercase letters, digits and dashes, starting with a letter or digit",
			applications.ErrPackageInvalid, id)
	}
	if isCatalogMetadataDirectory(id) {
		return "", fmt.Errorf("%w: id %q is reserved", applications.ErrPackageInvalid, id)
	}
	return id, nil
}

// isCatalogMetadataDirectory identifies directories that may sit beside
// applications without being one. Every other directory is validated as an
// application and fails the catalog if it does not parse, so the list is
// intentionally closed: it is the escape hatch for catalog-level material, not
// a place to put an application. The name is also refused as an uploaded
// package id, so a package can never shadow one.
func isCatalogMetadataDirectory(name string) bool {
	return name == "docs"
}
