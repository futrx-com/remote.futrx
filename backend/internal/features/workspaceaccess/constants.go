// Package workspaceaccess holds the constants of the workspace access
// feature: the workspace tools a caller may be allowed to use and the
// permission keys that guard them. Every layer of the feature imports it.
package workspaceaccess

// Workspace tools. Each is guarded by a project permission and a host
// permission, listed below.
const (
	Terminal = "terminal"
	Files    = "files"
	// Git guards nothing since Git History became an application, whose
	// backend answers project members. Its permissions stay registered
	// because stored policy that names an unregistered permission fails
	// startup.
	Git     = "git"
	Browser = "browser"
	// IDE is the preview capability that opens the project's IDE. It is
	// checked with RequireIDE, not as a tool, and has its own keys.
	IDE = "ide"
)

// Permission keys of the workspace tools. A project key is checked at the
// project's scope; a host key covers chats outside any project and is checked
// at platform scope. Stored policy names these keys, so renaming one needs a
// stored-record migration first.
const (
	TerminalPermission     = "workspace.terminal.use"
	HostTerminalPermission = "workspace.hostterminal.use"
	FilesPermission        = "workspace.files.use"
	HostFilesPermission    = "workspace.hostfiles.use"
	GitPermission          = "workspace.git.use"
	HostGitPermission      = "workspace.hostgit.use"
	BrowserPermission      = "workspace.browser.use"
	HostBrowserPermission  = "workspace.hostbrowser.use"
)

// Permission keys for opening the IDE: in a project, and from a chat outside
// any project.
const (
	IDEPermission     = "workspace.ide.open"
	HostIDEPermission = "workspace.hostide.open"
)
