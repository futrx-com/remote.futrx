package tests

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	"github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/user/transport"
)

// newUsersMux mounts the users routes over repo with the given sign-in.
func newUsersMux(repo *memoryRepository, answers signIn) *http.ServeMux {
	mux := http.NewServeMux()
	transport.New(service.New(repo, service.WithSignIn(answers))).RegisterRoutes(mux)
	return mux
}

// serve sends one request as caller, or as nobody when caller is nil.
func serve(mux *http.ServeMux, caller *coreaccess.Caller, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if caller != nil {
		request = request.WithContext(coretransport.WithCaller(request.Context(), *caller))
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func TestUsersRoutes(t *testing.T) {
	repo := newMemoryRepository(
		user.User{Email: "owner@example.com", Role: user.RoleAdmin, AddedAt: 1},
		user.User{Email: "member@example.com", AddedAt: 2},
	)
	mux := newUsersMux(repo, signIn{localAdmin: "local@example.com"})
	enabled := newUsersMux(repo, signIn{localAdmin: "local@example.com", googleEnabled: true})

	for _, tc := range []struct {
		name   string
		mux    *http.ServeMux
		caller *coreaccess.Caller
		method string
		path   string
		body   string
		status int
		want   string
	}{
		{"no caller", mux, nil, http.MethodGet, user.UsersRoute, "", http.StatusUnauthorized, "authentication required"},
		{"no caller on a user", mux, nil, http.MethodDelete, user.UserRoute + "member%40example.com", "", http.StatusUnauthorized, "authentication required"},
		{"member list", mux, &member, http.MethodGet, user.UsersRoute, "", http.StatusForbidden, "admin only"},
		{"member bad invite", enabled, &member, http.MethodPost, user.UsersRoute, "{", http.StatusForbidden, "admin only"},
		{"member bad path", mux, &member, http.MethodGet, user.UserRoute, "", http.StatusForbidden, "admin only"},
		{"list", mux, &admin, http.MethodGet, user.UsersRoute, "", http.StatusOK, `{"email":"member@example.com","role":"","addedAt":2,"passwordSignIn":false,"passwordChangePending":false}`},
		{"collection method", mux, &admin, http.MethodPut, user.UsersRoute, "", http.StatusMethodNotAllowed, "method not allowed"},
		{"invite without Google", mux, &admin, http.MethodPost, user.UsersRoute, "{", http.StatusConflict, "configure Google sign-in before adding users"},
		{"invite bad json", enabled, &admin, http.MethodPost, user.UsersRoute, "{", http.StatusBadRequest, "invalid json"},
		{"invite bad role", enabled, &admin, http.MethodPost, user.UsersRoute, `{"email":"new@example.com","role":"root"}`, http.StatusBadRequest, "role must be 'admin' or empty"},
		{"invite bad email", enabled, &admin, http.MethodPost, user.UsersRoute, `{"email":"nope"}`, http.StatusBadRequest, "invalid email"},
		{"invite taken", enabled, &admin, http.MethodPost, user.UsersRoute, `{"email":"member@example.com"}`, http.StatusConflict, "user already exists"},
		{"invite", enabled, &admin, http.MethodPost, user.UsersRoute, `{"email":"new@example.com","role":"admin"}`, http.StatusCreated, `"addedBy":"owner@example.com"`},
		{"missing email", mux, &admin, http.MethodDelete, user.UserRoute, "", http.StatusBadRequest, "missing email"},
		{"bad escape", mux, &admin, http.MethodDelete, user.UserRoute + "bad%25zz", "", http.StatusBadRequest, "invalid email path"},
		{"resource method", mux, &admin, http.MethodGet, user.UserRoute + "member%40example.com", "", http.StatusMethodNotAllowed, "method not allowed"},
		{"role method", mux, &admin, http.MethodPost, user.UserRoute + "member%40example.com/role", "", http.StatusMethodNotAllowed, "method not allowed"},
		{"role bad json", mux, &admin, http.MethodPut, user.UserRoute + "member%40example.com/role", "{", http.StatusBadRequest, "invalid json"},
		{"role bad role", mux, &admin, http.MethodPut, user.UserRoute + "member%40example.com/role", `{"role":"root"}`, http.StatusBadRequest, "role must be 'admin' or empty"},
		{"demote local", mux, &admin, http.MethodPut, user.UserRoute + "local%40example.com/role", `{"role":""}`, http.StatusConflict, "the local administrator cannot be demoted"},
		{"role unknown", mux, &admin, http.MethodPut, user.UserRoute + "ghost%40example.com/role", `{"role":""}`, http.StatusNotFound, "user not found"},
		{"promote", mux, &admin, http.MethodPut, user.UserRoute + "member%40example.com/role", `{"role":"admin"}`, http.StatusOK, `"role":"admin"`},
		{"remove local", mux, &admin, http.MethodDelete, user.UserRoute + "local%40example.com", "", http.StatusConflict, "the local administrator cannot be removed"},
		{"remove", mux, &admin, http.MethodDelete, user.UserRoute + "member%40example.com/ignored", "", http.StatusOK, `{"ok":true}`},
		{"remove unknown", mux, &admin, http.MethodDelete, user.UserRoute + "member%40example.com", "", http.StatusNotFound, "user not found"},
	} {
		got := serve(tc.mux, tc.caller, tc.method, tc.path, tc.body)
		if got.Code != tc.status || !strings.Contains(got.Body.String(), tc.want) {
			t.Fatalf("%s: %s %s = %d %s, want %d containing %q", tc.name, tc.method, tc.path, got.Code, got.Body, tc.status, tc.want)
		}
	}
}

// An empty directory lists as [] rather than null.
func TestUsersListIsNeverNull(t *testing.T) {
	got := serve(newUsersMux(newMemoryRepository(), signIn{}), &admin, http.MethodGet, user.UsersRoute, "")
	if got.Code != http.StatusOK || got.Body.String() != "[]\n" {
		t.Fatalf("list = %d %q, want 200 []", got.Code, got.Body)
	}
}

// A store failure is a 500 carrying its message.
func TestUsersRoutesAnswer500WhenTheStoreFails(t *testing.T) {
	mux := http.NewServeMux()
	transport.New(service.New(failingRepository{err: errors.New("disk on fire")})).RegisterRoutes(mux)
	got := serve(mux, &admin, http.MethodGet, user.UsersRoute, "")
	if got.Code != http.StatusInternalServerError || got.Body.String() != `{"error":"disk on fire"}`+"\n" {
		t.Fatalf("list = %d %q, want 500 with the store's message", got.Code, got.Body)
	}
}
