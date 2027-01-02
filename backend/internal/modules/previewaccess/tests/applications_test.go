package tests

import (
	"context"
	"net/http"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess/service"
)

// applicationPorts refuses port 18100 to everyone but the administrator and
// counts how often it was asked.
type applicationPorts struct{ asked int }

func (a *applicationPorts) AuthorizePort(ctx context.Context, project string, port int) error {
	a.asked++
	actor, _ := coreaccess.ActorFromContext(ctx)
	if project == projectID && port == 18100 && actor.Email != "admin@example.com" {
		return previewaccess.ErrApplicationDenied
	}
	return nil
}

// TestPreviewPortOfAnApplicationNeedsItsPermission checks that the preview
// address of an installed application's port is no way around its permissions.
func TestPreviewPortOfAnApplicationNeedsItsPermission(t *testing.T) {
	authSvc := newAuth(t, userDirectory{"admin@example.com": true, "member@example.com": false, "outsider@example.com": false})
	ports := &applicationPorts{}
	mux := verifyMux(service.New(authSvc, projectDirectory{members: map[string]bool{"member@example.com": true}}, service.WithApplications(ports)))
	for _, test := range []struct {
		email, port   string
		status, asked int
	}{
		{"", "18100", http.StatusFound, 0},
		{"outsider@example.com", "18100", http.StatusForbidden, 0},
		{"member@example.com", "18100", http.StatusForbidden, 1},
		{"member@example.com", "3000", http.StatusOK, 1},
		{"admin@example.com", "18100", http.StatusOK, 1},
	} {
		var cookie *http.Cookie
		if test.email != "" {
			value, err := authSvc.IssueSession(t.Context(), authservice.User{Email: test.email}, auth.SignInMethodPassword, "", "")
			if err != nil {
				t.Fatal(err)
			}
			cookie = &http.Cookie{Name: auth.SessionCookieName, Value: value}
		}
		ports.asked = 0
		r := verifyRequest(t, mux, verifyProjectSlug+"--"+test.port+".dev."+verifyBaseHost, "/", cookie)
		if r.Code != test.status || ports.asked != test.asked {
			t.Errorf("%q on %s: %d, asked %d times, want %d and %d", test.email, test.port, r.Code, ports.asked, test.status, test.asked)
		}
	}
}
