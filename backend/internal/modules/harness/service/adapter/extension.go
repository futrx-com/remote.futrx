package adapter

import (
	"fmt"
	"slices"
)

// Extension is something installed into a CLI home that adds to the CLI,
// such as a plugin or an MCP server the CLI keeps in its own configuration.
// An ExtensionManager lists, installs, removes, enables, and disables them.
// Extensions installed in the default home reach saved accounts through
// Home.Shared.
type Extension struct {
	Kind ExtensionKind
	// ID is the CLI's own name for it, such as "review@acme-plugins".
	ID      string
	Label   string
	Version string
	// Source is where it was installed from, such as a marketplace or URL.
	Source  string
	Enabled bool
}

// ExtensionKind names a kind of extension, such as ExtensionPlugin.
type ExtensionKind string

// ExtensionSupport is the manifest's Extensions section: which kinds of
// extension the adapter can list, install, remove, and turn on or off in a
// CLI home. Listing any kind needs an ExtensionManager.
type ExtensionSupport struct {
	// Kinds lists what the adapter manages, such as ExtensionPlugin. Empty
	// means it manages none.
	Kinds []ExtensionKind
}

// valid reports whether k is ExtensionPlugin or ExtensionMCPServer.
func (k ExtensionKind) valid() bool {
	return k == ExtensionPlugin || k == ExtensionMCPServer
}

// problems returns the unknown or repeated kinds of e.
func (e ExtensionSupport) problems() []string {
	var problems []string
	for index, kind := range e.Kinds {
		if !kind.valid() || slices.Index(e.Kinds, kind) != index {
			problems = append(problems, fmt.Sprintf("Extensions.Kinds has an unknown or repeated kind %q", kind))
		}
	}
	return problems
}
