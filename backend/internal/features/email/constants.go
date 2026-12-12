// Package email holds the constants and sentinel errors of the email
// feature. Every layer of the feature imports it.
package email

import "time"

// Routes of the feature's HTTP API.
const (
	SettingsRoute = "/api/admin/email"
	TestRoute     = "/api/admin/email/test"
)

// MaxRequestBytes is the largest request body the API reads.
const MaxRequestBytes = 1 << 16

// ConfigurationFile is the server's single SMTP configuration, directly in
// DATA_DIR. Its absence is the "not configured" state.
const ConfigurationFile = "smtp.json"

// ConfigurationRecordVersion is the persisted schema version. Version 1 was
// the unreleased Gmail-only MVP record (address + appPassword); it is not
// migrated, per the provider-neutral SMTP refactor plan, because no
// version-1 install was ever a supported release.
const ConfigurationRecordVersion = 2

// TLS modes select how the SMTP integration secures the connection.
const (
	// TLSModeSTARTTLS requires the server to advertise STARTTLS and upgrades
	// to it before any credential or message data is sent.
	TLSModeSTARTTLS = "starttls"
	// TLSModeImplicit establishes TLS before any SMTP conversation begins.
	TLSModeImplicit = "implicit"
	// TLSModeNone sends no TLS at all. Only valid paired with
	// AuthenticationNone, so credentials are never sent in the clear.
	TLSModeNone = "none"
)

// Authentication modes select how the SMTP integration authenticates.
const (
	AuthenticationPlain = "plain"
	AuthenticationLogin = "login"
	AuthenticationNone  = "none"
)

// DeliveryTimeout bounds a background send. It matches push's delivery
// budget: long enough for a TLS handshake and an SMTP conversation, short
// enough that a hung server cannot pin a goroutine forever.
const DeliveryTimeout = 30 * time.Second

// MaxConcurrentSends bounds how many SMTP sessions this process holds open at
// once. Each recipient of each Mail is its own session (see Mail.Build), so a
// mail with many recipients - or many mails in flight together - could
// otherwise open unbounded connections against the SMTP server and pile up
// unbounded goroutines. A background send blocks here before dialing, so the
// goroutine count can grow but the concurrent SMTP work cannot.
const MaxConcurrentSends = 20

// LogoContentID is the fixed MIME Content-ID every outbound HTML message's
// inline logo is embedded under. The rendered shell's `<img src="cid:...">`
// (ShellHead) and the SMTP integration's embedded image part must agree on
// this exact value, so both use this constant.
const LogoContentID = "remote-logo"

// The branded shell every outbound email is rendered into: dark ground, white
// rounded card, gradient accent bar, logo lockup, separator, then the caller's
// content, then the footer. Table-based layout with all styles inline, because
// Gmail, Outlook and Yahoo strip <style> blocks and ignore most modern CSS.
//
// Splitting this out of HTMLTemplate is what lets a Mail compose arbitrary
// blocks into the content cell without every caller re-deriving email-safe
// markup. The markup itself is unchanged from the original single-purpose
// template.
//
// The logo is referenced by cid:, not a data: URI or a hosted URL: Gmail and
// some other webmail clients strip data: URI images on display, and a hosted
// URL would require the server to be publicly reachable and would leak a
// request to it whenever the message is opened. integration/smtp embeds the
// matching image as an inline MIME part under the same Content-ID whenever
// it builds a message with an HTML body - see its buildRFC5322.
const ShellHead = `<!DOCTYPE html>
<html lang="en" xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<meta http-equiv="X-UA-Compatible" content="IE=edge">
<meta name="color-scheme" content="light dark">
<title>Remote</title>
<!--[if mso]>
<style>table,td{font-family:Arial,Helvetica,sans-serif!important}</style>
<![endif]-->
</head>
<body style="margin:0;padding:0;background-color:#0e0f12;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;-webkit-font-smoothing:antialiased;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#0e0f12;">
<tr><td align="center" style="padding:40px 16px;">

<!-- Card -->
<table role="presentation" width="560" cellpadding="0" cellspacing="0" border="0" style="max-width:560px;width:100%;background-color:#ffffff;border-radius:12px;overflow:hidden;">

<!-- Gradient accent bar -->
<tr><td style="height:3px;background:linear-gradient(90deg,#2f6feb,#60c8ff);font-size:0;line-height:0;">&nbsp;</td></tr>

<!-- Logo area -->
<tr><td align="center" style="padding:36px 40px 0 40px;">
<table role="presentation" cellpadding="0" cellspacing="0" border="0"><tr><td align="center">
<img src="cid:` + LogoContentID + `" alt="Remote" width="48" height="48" style="display:block;border:0;width:48px;height:48px;">
</td></tr><tr><td align="center" style="padding-top:12px;">
<span style="font-size:22px;font-weight:700;color:#2f6feb;letter-spacing:-0.02em;">Remote</span>
</td></tr></table>
</td></tr>

<!-- Separator -->
<tr><td style="padding:24px 40px 0 40px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
<tr><td style="height:1px;background-color:#e5e7eb;font-size:0;line-height:0;">&nbsp;</td></tr>
</table>
</td></tr>

<!-- Content -->
<tr><td align="center" style="padding:32px 40px 40px 40px;">
`

// ShellTail closes the card ShellHead opens, with the footer.
const ShellTail = `
</td></tr>

<!-- Footer -->
<tr><td style="background-color:#f4f5f8;border-radius:0 0 12px 12px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
<tr><td align="center" style="padding:20px 40px;">
<p style="margin:0;font-size:12px;line-height:1.5;color:#8e8f99;">
Sent by Remote &middot; Powered by FutrX
</p>
</td></tr>
</table>
</td></tr>

</table>
<!-- /Card -->

</td></tr>
</table>
</body>
</html>`

// TextFooter is the plain-text counterpart of the HTML footer, appended to
// every generated text/plain alternative so both parts carry the same
// attribution.
const TextFooter = "Sent by Remote · Powered by FutrX"

// BlockGap is the vertical space between stacked blocks. It is applied as
// cell padding rather than a margin because Outlook drops margins on block
// elements.
const BlockGap = `padding:0 0 20px 0;`

// SMTPDialTimeout bounds how long the SMTP integration waits to connect,
// upgrade TLS, authenticate, and complete one verify or send operation
// before giving up.
const SMTPDialTimeout = 15 * time.Second
