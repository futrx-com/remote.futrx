package tests

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
)

func TestNormalizeName(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
		err  error
	}{
		{"trims and joins lines", "  Sam \n  Lee ", "Sam Lee", nil},
		{"empty clears", " \t ", "", nil},
		{"other scripts", "محمد علي", "محمد علي", nil},
		{"joined emoji", "Sam 👩\u200d💻", "Sam 👩\u200d💻", nil},
		{"longest", strings.Repeat("é", user.MaxNameLength), strings.Repeat("é", user.MaxNameLength), nil},
		{"too long", strings.Repeat("é", user.MaxNameLength+1), "", user.ErrInvalidName},
		{"reversed text", "Sam \u202eeeL", "", user.ErrInvalidName},
		{"control character", "Sam\x00", "", user.ErrInvalidName},
		{"broken encoding", "Sam\xff", "", user.ErrInvalidName},
	} {
		got, err := user.NormalizeName(tc.in)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s: NormalizeName(%q) = %q, %v; want %q, %v", tc.name, tc.in, got, err, tc.want, tc.err)
		}
	}
}

func TestAUserNamesThemselvesAndOthersSeeIt(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryRepository(
		user.User{Email: "owner@example.com", Role: user.RoleAdmin, AddedAt: 1},
		user.User{Email: "member@example.com", AddedAt: 2},
	)
	log := &auditLog{}
	svc := service.New(repo, service.WithAudit(log))

	name, err := svc.SetOwnName(ctx, coreaccess.Caller{Email: "Member@Example.com"}, " Sam  Lee ")
	if err != nil || name != "Sam Lee" {
		t.Fatalf("SetOwnName = %q, %v", name, err)
	}
	names, err := svc.Names(ctx, []string{"MEMBER@example.com", "owner@example.com", "ghost@example.com"})
	if want := map[string]string{"member@example.com": "Sam Lee"}; err != nil || !reflect.DeepEqual(names, want) {
		t.Fatalf("Names = %v, %v; want %v", names, err, want)
	}
	if got := log.actions(); !reflect.DeepEqual(got, []string{coreaudit.ActionUserNameChange}) {
		t.Fatalf("audited %v", got)
	}

	if _, err := svc.SetOwnName(ctx, coreaccess.Caller{Email: "member@example.com"}, ""); err != nil {
		t.Fatal(err)
	}
	if names, err := svc.Names(ctx, []string{"member@example.com"}); err != nil || len(names) != 0 {
		t.Fatalf("after clearing, Names = %v, %v", names, err)
	}
	if _, err := svc.SetOwnName(ctx, coreaccess.Caller{Email: "ghost@example.com"}, "Ghost"); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("unregistered caller: %v", err)
	}
}

func TestNameRoutes(t *testing.T) {
	repo := newMemoryRepository(user.User{Email: "member@example.com", AddedAt: 2})
	mux := newUsersMux(repo, signIn{})
	lookup := user.NamesRoute + "?" + url.Values{user.EmailParam: {"member@example.com", "ghost@example.com"}}.Encode()
	tooMany := user.NamesRoute + "?" + strings.Repeat(user.EmailParam+"=a%40b.c&", user.MaxNamesPerRequest+1)

	for _, tc := range []struct {
		name   string
		caller *coreaccess.Caller
		method string
		path   string
		body   string
		status int
		want   string
	}{
		{"names without a caller", nil, http.MethodGet, lookup, "", http.StatusUnauthorized, "authentication required"},
		{"rename without a caller", nil, http.MethodPut, user.OwnNameRoute, `{"name":"Sam"}`, http.StatusUnauthorized, "authentication required"},
		{"nobody is named yet", &member, http.MethodGet, lookup, "", http.StatusOK, "{}"},
		{"rename", &member, http.MethodPut, user.OwnNameRoute, `{"name":" Sam "}`, http.StatusOK, `{"name":"Sam"}`},
		{"names", &member, http.MethodGet, lookup, "", http.StatusOK, `{"member@example.com":"Sam"}`},
		{"no addresses", &member, http.MethodGet, user.NamesRoute, "", http.StatusOK, "{}"},
		{"too many addresses", &member, http.MethodGet, tooMany, "", http.StatusBadRequest, "too many emails"},
		{"bad json", &member, http.MethodPut, user.OwnNameRoute, "{", http.StatusBadRequest, "invalid json"},
		{"bad name", &member, http.MethodPut, user.OwnNameRoute, `{"name":"` + strings.Repeat("a", 81) + `"}`, http.StatusBadRequest, "invalid name"},
		{"names method", &member, http.MethodPost, user.NamesRoute, "", http.StatusMethodNotAllowed, "method not allowed"},
		{"rename method", &member, http.MethodGet, user.OwnNameRoute, "", http.StatusMethodNotAllowed, "method not allowed"},
	} {
		got := serve(mux, tc.caller, tc.method, tc.path, tc.body)
		if got.Code != tc.status || !strings.Contains(got.Body.String(), tc.want) {
			t.Errorf("%s: %d %s; want %d %s", tc.name, got.Code, got.Body, tc.status, tc.want)
		}
	}
}

func TestANameSurvivesRoleChangesAndRestarts(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	store := newStore(t, dataDir)
	if err := store.Add(ctx, user.User{Email: "member@example.com", AddedAt: 2}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetName(ctx, "Member@example.com", "Sam"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetRole(ctx, "member@example.com", user.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	got, err := newStore(t, dataDir).Get(ctx, "member@example.com")
	if err != nil || got == nil || got.Name != "Sam" || got.Role != user.RoleAdmin {
		t.Fatalf("stored user = %+v, %v", got, err)
	}
	if err := store.SetName(ctx, "ghost@example.com", "Ghost"); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
	if err := store.SetName(ctx, " ", "Nobody"); !errors.Is(err, user.ErrInvalidEmail) {
		t.Fatalf("blank email: %v", err)
	}
}
