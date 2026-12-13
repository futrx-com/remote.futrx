package email

// SMTPConfiguration is the complete, secret-bearing SMTP account the server
// sends through. It is write-only above the store and sender: nothing above
// the service ever reads Password back out for display.
type SMTPConfiguration struct {
	Host           string
	Port           uint16
	TLSMode        TLSMode
	Authentication AuthenticationMode
	Username       string
	Password       string
	FromAddress    string
}

// TLSMode selects how the SMTP integration secures the connection: starttls,
// implicit, or none.
type TLSMode string

// AuthenticationMode selects how the SMTP integration authenticates: plain,
// login, or none.
type AuthenticationMode string

// Valid reports whether the mode is one the SMTP integration supports.
func (m TLSMode) Valid() bool {
	switch m {
	case TLSModeSTARTTLS, TLSModeImplicit, TLSModeNone:
		return true
	default:
		return false
	}
}

// Valid reports whether the mode is one the SMTP integration supports.
func (m AuthenticationMode) Valid() bool {
	switch m {
	case AuthenticationPlain, AuthenticationLogin, AuthenticationNone:
		return true
	default:
		return false
	}
}
