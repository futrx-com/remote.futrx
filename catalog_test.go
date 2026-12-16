package catalog_test

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/pkg/applicationtest"
)

// TestApplicationTestBuildsInCatalogModule keeps the source validation helper
// and its dependencies buildable even when the base catalog contains no
// applications.
func TestApplicationTestBuildsInCatalogModule(t *testing.T) {
	applicationtest.Registry(t)
}
