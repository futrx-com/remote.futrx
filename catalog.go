// Package catalog embeds the base applications directory. Remote ships it
// without application packages. Development builds can populate it with author
// fixtures.
//
// The root module owns the embed directive because go:embed cannot reach above
// its package directory. The backend imports this local module through a
// replace directive.
package catalog

import "embed"

// FS supplies the base catalog. Server commands also load the verified
// packages under DATA_DIR/app-packages.
//
//go:embed applications
var FS embed.FS
