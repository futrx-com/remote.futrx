package applications

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// applicationIDPattern restricts IDs to names safe for package directories,
// URL path segments and container identifiers.
var applicationIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ValidApplicationID reports whether id can name an application: lowercase
// letters, digits and dashes, starting with a letter or digit.
func ValidApplicationID(id string) bool {
	return applicationIDPattern.MatchString(id)
}

// PackageID reads the ID from application.json. Renaming a ZIP cannot change
// the identity of the package.
func PackageID(manifest []byte) (string, error) {
	var claimed struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(manifest, &claimed); err != nil {
		return "", fmt.Errorf("%w: application.json is not valid JSON (%s)", ErrPackageInvalid, err)
	}
	id := strings.TrimSpace(claimed.ID)
	if id == "" {
		return "", fmt.Errorf(
			`%w: application.json must set "id" — it is the application's permanent identity`,
			ErrPackageInvalid)
	}
	if !ValidApplicationID(id) {
		return "", fmt.Errorf(
			"%w: id %q must be lowercase letters, digits and dashes, starting with a letter or digit",
			ErrPackageInvalid, id)
	}
	if IsCatalogMetadataDirectory(id) {
		return "", fmt.Errorf("%w: id %q is reserved", ErrPackageInvalid, id)
	}
	return id, nil
}

// IsCatalogMetadataDirectory identifies directories that may sit beside
// applications without being one. Every other directory is validated as an
// application and fails the catalog if it does not parse, so the list is
// intentionally closed: it is the escape hatch for catalog-level material, not
// a place to put an application. The name is also refused as a stored
// package id, so a package can never shadow one.
func IsCatalogMetadataDirectory(name string) bool {
	return name == "docs"
}
