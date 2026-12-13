// Package previewaccess holds the constants and sentinel errors of the
// preview access feature. Every layer of the feature imports it.
package previewaccess

// VerifyRoute is the forward-auth check the edge proxy calls before every
// request to a project's dev URLs. The Caddy configuration names it.
const VerifyRoute = "/auth/verify"

// ShareCookieName carries the signed grant a public-preview visitor receives
// after their share token was accepted once. It is set without a Domain, so
// the browser scopes it to the single preview hostname it was issued for and
// it never reaches the main application or another project.
const ShareCookieName = "remote_share"

// Ports of a project's preview host that serve a workspace tool rather than
// the project's own application. They need the matching workspace permission
// and never accept a share link.
const (
	IDEPort      = 8842
	TerminalPort = 8843
	FilesPort    = 8844
	BrowserPort  = 9222
)
