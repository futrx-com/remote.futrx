package main

import (
	"context"
	"errors"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess"
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess/service"
	previewaccesstransport "github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess/transport"
)

// previewApplications lets the preview check ask the applications service,
// which is built after it.
type previewApplications struct {
	service **applicationsservice.Service
}

// newPreviewAccessRoutes returns /auth/verify, which reads the browser
// session with the auth module's session token.
func newPreviewAccessRoutes(svc *previewaccessservice.Service) *previewaccesstransport.Handler {
	return previewaccesstransport.New(svc, previewaccesstransport.Config{SessionToken: sessionToken})
}

// AuthorizePort checks the caller against the applications on port.
func (p previewApplications) AuthorizePort(ctx context.Context, projectID string, port int) error {
	if *p.service == nil {
		return applications.ErrUnavailable
	}
	err := (*p.service).AuthorizePort(ctx, projectID, port)
	if errors.Is(err, applications.ErrAccessDenied) || errors.Is(err, applications.ErrAccessUnauthenticated) {
		return previewaccess.ErrApplicationDenied
	}
	return err
}
