package app

import (
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	previewaccesstransport "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/transport"
)

// newPreviewAccessRoutes returns /auth/verify, which reads the browser
// session with the auth feature's session token.
func newPreviewAccessRoutes(svc *previewaccessservice.Service) *previewaccesstransport.Handler {
	return previewaccesstransport.New(svc, previewaccesstransport.Config{SessionToken: sessionToken})
}
