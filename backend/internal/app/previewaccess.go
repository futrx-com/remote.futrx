package app

import (
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/previewaccess/service"
	previewaccesstransport "github.com/futrx-com/remote.futrx.com/internal/previewaccess/transport"
)

// newPreviewAccessRoutes returns /auth/verify, which reads the browser
// session with the auth module's session token.
func newPreviewAccessRoutes(svc *previewaccessservice.Service) *previewaccesstransport.Handler {
	return previewaccesstransport.New(svc, previewaccesstransport.Config{SessionToken: sessionToken})
}
