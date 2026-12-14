package app

import (
	"github.com/futrx-com/remote.futrx.com/internal/email"
	emailsmtp "github.com/futrx-com/remote.futrx.com/internal/email/integration/smtp"
	emailservice "github.com/futrx-com/remote.futrx.com/internal/email/service"
	emailtransport "github.com/futrx-com/remote.futrx.com/internal/email/transport"
)

// newEmailRoutes returns the email settings routes.
func newEmailRoutes(deps Dependencies) *emailtransport.Handler {
	return emailtransport.New(deps.Services.Email)
}

// newEmailService opens the email module over its settings in dataDir. It
// sends through SMTP; smtp.Client satisfies the module's Sender directly, so
// no adapter sits between them.
func newEmailService(dataDir string) *emailservice.Service {
	return emailservice.Open(dataDir, emailsmtp.New(email.SMTPDialTimeout))
}
