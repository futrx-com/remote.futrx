package httphandlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Applications reach a server only as marketplace releases. The package routes
// list and remove what is stored; there is no way left to upload one.
func TestPackageRoutesListAndRemoveButRefuseUploads(t *testing.T) {
	f := newWebFixture(t, "https://remote.test")
	mux := http.NewServeMux()
	f.apps.RegisterRoutes(mux)
	admin := f.cookie(t, "admin@example.test")

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/api/applications/packages", http.StatusMethodNotAllowed},
		{http.MethodPut, "/api/applications/packages", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/applications/packages/app", http.StatusMethodNotAllowed},
		// The fixture server has no package store, so the surviving routes
		// reach the service and report that, rather than refusing the method.
		{http.MethodGet, "/api/applications/packages", http.StatusServiceUnavailable},
		{http.MethodDelete, "/api/applications/packages/app", http.StatusServiceUnavailable},
	} {
		request := httptest.NewRequest(tc.method, tc.path, nil)
		request.AddCookie(admin)
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)
		if recorder.Code != tc.want {
			t.Errorf("%s %s: status = %d, want %d: %s", tc.method, tc.path, recorder.Code, tc.want, recorder.Body)
		}
	}
}
