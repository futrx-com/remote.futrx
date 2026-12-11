package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
)

type registeredMembers map[string]bool

func (members registeredMembers) IsRegistered(_ context.Context, email string) (bool, error) {
	return members[email], nil
}

func TestMembershipRoutesUseTheAuthenticatedCaller(t *testing.T) {
	projects, _, _ := authorizationTestService(allowAllAuthorizer{})
	const member = "member@example.com"
	if err := projects.AddAccess(context.Background(), "abcd", member); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	transport.New(projects, transport.Config{Members: registeredMembers{member: true}}).RegisterRoutes(mux)
	for _, tc := range []struct {
		name               string
		caller             coreaccess.Caller
		method, path, body string
		want               int
	}{
		{"anonymous", coreaccess.Caller{}, "GET", "/api/projects/abcd/access", "", 401},
		{"outsider", coreaccess.Caller{Email: "other@example.com"}, "GET", "/api/projects/abcd/access", "", 403},
		{"unregistered account", coreaccess.Caller{Email: member}, "POST", "/api/projects/abcd/access", `{"email":"unknown@example.com"}`, 404},
		{"member cannot orphan project", coreaccess.Caller{Email: member}, "DELETE", "/api/projects/abcd/access/" + member, "", 409},
		{"administrator can remove final member", coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}, "DELETE", "/api/projects/abcd/access/" + member, "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.caller.Email != "" {
				r = r.WithContext(coretransport.WithCaller(r.Context(), tc.caller))
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("%s %s: got %d (%s), want %d", tc.method, tc.path, w.Code, w.Body, tc.want)
			}
		})
	}
	if members, err := projects.ListAccess(context.Background(), service.ID("abcd")); err != nil || len(members) != 0 {
		t.Fatalf("final members = %v, %v", members, err)
	}
}
