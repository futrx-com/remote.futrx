package tests

import (
	"errors"
	"fmt"
	"net/http"
	"syscall"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
)

// Every error the applications service defines has to reach the caller as the
// kind of answer it is. A 500 tells the user that Remote broke and that
// retrying might help, so anything the caller could have avoided — asking a
// portless app to change its port, say — must not arrive as one.
func TestSendAppErrorMapsServiceErrorsToStatuses(t *testing.T) {
	cases := map[error]int{
		applications.ErrNotFound:          http.StatusNotFound,
		applications.ErrBackendAccess:     http.StatusForbidden,
		applications.ErrAlreadyInstalled:  http.StatusConflict,
		applications.ErrInstallInProgress: http.StatusConflict,
		applications.ErrNotSupported:      http.StatusUnprocessableEntity,
		applications.ErrScope:             http.StatusBadRequest,
		applications.ErrUnavailable:       http.StatusServiceUnavailable,
		errors.New("disk on fire"):        http.StatusInternalServerError,

		applications.ErrNoBackend:              http.StatusNotFound,
		applications.ErrPackageNotFound:        http.StatusNotFound,
		applications.ErrAdminRequired:          http.StatusForbidden,
		applications.ErrAccessDenied:           http.StatusForbidden,
		applications.ErrAccessUnauthenticated:  http.StatusUnauthorized,
		applications.ErrInvalidState:           http.StatusConflict,
		applications.ErrNotRunning:             http.StatusConflict,
		applications.ErrBlocked:                http.StatusConflict,
		applications.ErrPackageInUse:           http.StatusConflict,
		applications.ErrPackageReserved:        http.StatusConflict,
		applications.ErrPackageInvalid:         http.StatusUnprocessableEntity,
		syscall.ENOSPC:                         http.StatusInsufficientStorage,
		syscall.EDQUOT:                         http.StatusInsufficientStorage,
		applications.ErrPackagesUnavailable:    http.StatusServiceUnavailable,
		applications.ErrMarketplaceUnavailable: http.StatusServiceUnavailable,
		applications.ErrUnknownApplication:     http.StatusBadRequest,
		applications.ErrProjectneeded:          http.StatusBadRequest,
		applications.ErrRequiredEnv:            http.StatusBadRequest,
		applications.ErrInvalidEnv:             http.StatusBadRequest,
		applications.ErrPortRange:              http.StatusBadRequest,
	}
	// The store fails the read the admin route makes first, so whatever it
	// returns is what the route has to answer.
	store := httpNewStore(applications.Instance{ID: "g1", ApplicationID: "db", Scope: applications.ScopeGlobal, Status: applications.StatusRunning})
	mux := httpMux(transport.New(service.New(httpNewRegistry(), store, nil, nil, nil)))
	for err, want := range cases {
		// Wrapped, because that is how the service returns them: the sentinel
		// carries the class and the wrapping carries which application it was about.
		wrapped := fmt.Errorf("%w: some-application", err)
		store.failGet(func(int) bool { return true }, wrapped)
		recorder := httpServe(mux, httpRequest(http.MethodGet, "/api/applications/g1", "", httpAdmin))
		if recorder.Code != want {
			t.Errorf("%v: status = %d, want %d", err, recorder.Code, want)
		}
	}
}
