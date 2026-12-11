package catalog_test

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/pkg/applicationtest"
)

// TestApplicationTestBuildsInCatalogModule loads this module's catalog through
// pkg/applicationtest, the helper that futrx-com/remote-applications' app tests
// import when its marketplace check vets and tests each application inside
// this module. applications/ is empty here, so without this test nothing in the
// module imports the helper, and a backend dependency missing from go.mod or
// go.sum would only surface as every application check failing there.
func TestApplicationTestBuildsInCatalogModule(t *testing.T) {
	applicationtest.Registry(t)
}
