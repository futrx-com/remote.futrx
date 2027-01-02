package applications

import (
	"embed"
	"io/fs"
)

// ModulePath and ImportPath keep the SDK import path consistent in application
// source trees and the generated development module.
const (
	ModulePath = "github.com/futrx-com/remote.futrx.com"
	ImportPath = ModulePath + "/pkg/applications"
	// PackageDir is where Source's files belong relative to a module root.
	PackageDir = "pkg/applications"
)

// Development tools embed the SDK sources to build backend fixtures in a
// temporary module. Remote runs the executable supplied by a verified package.
//
// List files explicitly to exclude tests. TestSourceCoversEveryFile checks
// that the list is complete.
//
//go:embed contract.go agent_turns.go events.go mail.go secrets.go router.go request.go response.go source.go rpc/client.go rpc/agent_turns.go rpc/mail.go rpc/secrets.go rpc/rpc.go rpc/server.go rpc/wire.go
var sdkSource embed.FS

// Source returns the SDK's own Go source, rooted at this package's directory:
// "contract.go", "rpc/rpc.go", and so on.
func Source() fs.FS { return sdkSource }
