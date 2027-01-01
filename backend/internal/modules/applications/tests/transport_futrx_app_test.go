package tests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
)

// Remote's own pages get the final address, and older clients still find the
// web route they know in the catalog.
func TestHTTPFutrxAppInstance(t *testing.T) {
	svc, _, _ := futrxSetup(httpNewRegistry(futrxApplication("notes", "build-1")))
	handler := transport.New(svc)
	send := func(method, target, body string) (int, string) {
		t.Helper()
		recorder := httpServeProject(handler, httpRequest(method, target, body, httpMember))
		return recorder.Code, recorder.Body.String()
	}

	status, body := send(http.MethodPost, "/api/projects/p1/applications", `{"applicationId":"notes"}`)
	var view struct{ ID, Status, LaunchURL string }
	if err := json.Unmarshal([]byte(body), &view); err != nil || status != http.StatusCreated {
		t.Fatalf("install = %d %s (%v)", status, body, err)
	}
	if view.LaunchURL != "https://notes--garden.remote.test/" {
		t.Errorf("launch URL = %q", view.LaunchURL)
	}

	target := "/api/projects/p1/applications/" + view.ID
	if status, body = send(http.MethodGet, target+"/logs", ""); status != http.StatusOK || strings.TrimSpace(body) != `{"logs":"log of notes"}` {
		t.Errorf("logs = %d %s", status, body)
	}
	if status, _ = send(http.MethodPost, target+"/logs", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("logs are read only, got %d", status)
	}
	if status, _ = send(http.MethodGet, "/api/projects/p2/applications/"+view.ID+"/logs", ""); status != http.StatusNotFound {
		t.Errorf("another project's logs = %d", status)
	}

	view.LaunchURL = ""
	if status, body = send(http.MethodPost, target+"/stop", ""); status != http.StatusOK {
		t.Fatalf("stop = %d %s", status, body)
	}
	if err := json.Unmarshal([]byte(body), &view); err != nil || view.Status != string(applications.StatusStopped) || view.LaunchURL != "" {
		t.Errorf("a stopped app is not offered: %s (%v)", body, err)
	}

	raw, err := json.Marshal(futrxApplication("notes", "build-1"))
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Web      *service.ApplicationWeb
		FutrxApp *service.ApplicationFutrxApp
	}
	if err := json.Unmarshal(raw, &wire); err != nil || wire.FutrxApp == nil || wire.Web == nil || wire.Web.Subdomain != "notes" {
		t.Errorf("catalog entry = %s (%v)", raw, err)
	}
}

// A FutrX app is reached through the address on its record: directly and from
// links made before it had one.
func TestWebGatewayServesFutrxApps(t *testing.T) {
	setup := webNewSetup(t, webEchoUpstream(t))
	setup.registry.update("editor", func(app *service.Application) {
		app.Web = nil
		app.FutrxApp = &service.ApplicationFutrxApp{Build: "build-2"}
	})
	instance, _ := setup.store.instance("e1")
	instance.FutrxApp = &applications.FutrxAppInstance{Subdomain: "write", Port: 18107, Build: "build-1"}
	if err := setup.store.Put(t.Context(), instance); err != nil {
		t.Fatal(err)
	}
	handler := setup.handler()

	launch := webSend(handler, http.MethodGet, "https://remote.test/apps/project/editor/page?x=1", httpMember)
	if location := launch.Header().Get("Location"); launch.Code != http.StatusFound || location != "https://write--project.remote.test/page?x=1" {
		t.Errorf("old link = %d %q", launch.Code, location)
	}
	served := webSend(handler, http.MethodGet, "https://write--project.remote.test/page", httpMember)
	if served.Code != http.StatusOK || served.Body.String() != "APPLICATION /page" {
		t.Errorf("served = %d %s", served.Code, served.Body)
	}
	if addr := <-setup.dialed; !strings.HasSuffix(addr, ":18107") {
		t.Errorf("dialed %s", addr)
	}
	httpCheckStatus(t, "not a member", webSend(handler, http.MethodGet, "https://write--project.remote.test/", httpOther), http.StatusNotFound)

	instance.Status = applications.StatusStopped
	if err := setup.store.Put(t.Context(), instance); err != nil {
		t.Fatal(err)
	}
	httpCheckStatus(t, "stopped", webSend(handler, http.MethodGet, "https://write--project.remote.test/", httpMember), http.StatusNotFound)
}
