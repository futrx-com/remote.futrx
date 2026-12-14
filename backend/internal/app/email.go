package app

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	emailsmtp "github.com/futrx-com/remote.futrx.com/internal/features/email/integration/smtp"
	emailservice "github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	emailtransport "github.com/futrx-com/remote.futrx.com/internal/features/email/transport"
)

// newEmailRoutes returns the email settings routes.
func newEmailRoutes(deps Dependencies) *emailtransport.Handler {
	return emailtransport.New(deps.Services.Email)
}

// newEmailService opens the email feature over its settings in dataDir. It
// sends through SMTP; smtp.Client satisfies the feature's Sender directly, so
// no adapter sits between them.
func newEmailService(dataDir string) *emailservice.Service {
	return emailservice.Open(dataDir, emailsmtp.New(email.SMTPDialTimeout))
}
