package smtp

import _ "embed"

// logoPNG is the branded logo image embedded into every outbound HTML
// message as an inline MIME part under email.LogoContentID, referenced from
// the HTML via cid: rather than a data: URI (which Gmail and some other
// webmail clients strip on display) or a hosted URL (which would require the
// server to be publicly reachable and would leak a request to it whenever the
// message is opened).
//
//go:embed logo.png
var logoPNG []byte
