package tests

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/transport"
)

func TestTransportLimitResets(t *testing.T) {
	admin := &coreaccess.Caller{Email: "admin@example.com", Sub: "admin", IsAdmin: true}
	member := &coreaccess.Caller{Email: "member@example.com", Sub: "member"}
	const path = "/api/agent-limit-resets"
	const use = `{"provider":"codex","accountId":"work","resetId":"credit-1","attemptId":"attempt-1"}`
	const listed = `"accounts":[{"provider":"codex","accountId":"work","available":1,"items":[{"id":"credit-1","expiresAt":9000}]}]}`
	for _, test := range []struct {
		name      string
		method    string
		path      string
		body      string
		caller    *coreaccess.Caller
		useErr    error
		status    int
		want      string
		used      []string
		refreshes [2]int // Refresh, RefreshResets
	}{
		{name: "nobody signed in", method: http.MethodGet, path: path, status: 401, want: `{"error":"authentication required"}`},
		{name: "member reads", method: http.MethodGet, path: path, caller: member, status: 403, want: `{"error":"admin only"}`},
		{name: "member uses", method: http.MethodPost, path: path, body: use, caller: member, status: 403, want: `{"error":"admin only"}`},
		{name: "wrong method", method: http.MethodDelete, path: path, caller: admin, status: 405, want: `{"error":"method not allowed"}`},
		{name: "background check", method: http.MethodGet, path: path, caller: admin, status: 200, want: `{` + listed, refreshes: [2]int{0, 1}},
		{name: "settings", method: http.MethodGet, path: path + "?fresh=true", caller: admin, status: 200, want: `{` + listed, refreshes: [2]int{1, 0}},
		{name: "use", method: http.MethodPost, path: path, body: use, caller: admin, status: 200, want: `{"outcome":"reset",` + listed, used: []string{"codex/work/credit-1/attempt-1"}},
		{name: "no attempt", method: http.MethodPost, path: path, body: `{"provider":"codex"}`, caller: admin, status: 400, want: `{"error":"provider and attemptId are required"}`},
		{name: "busy", method: http.MethodPost, path: path, body: use, caller: admin, useErr: service.ErrLimitResetBusy, status: 409, want: `{"error":"this account is in use; try again when its chats finish"}`, used: []string{"codex/work/credit-1/attempt-1"}},
		{name: "unsupported", method: http.MethodPost, path: path, body: use, caller: admin, useErr: service.ErrLimitResetsUnsupported, status: 400, want: `{"error":"this harness does not let Remote use limit resets"}`, used: []string{"codex/work/credit-1/attempt-1"}},
		{name: "unknown account", method: http.MethodPost, path: path, body: use, caller: admin, useErr: auth.ErrAccountNotFound, status: 404, want: `{"error":"` + auth.ErrAccountNotFound.Error() + `"}`, used: []string{"codex/work/credit-1/attempt-1"}},
		{name: "not confirmed", method: http.MethodPost, path: path, body: use, caller: admin, useErr: errors.New("token sk-secret rejected"), status: 502, want: `{"error":"the provider did not confirm the reset; try again to repeat the same request"}`, used: []string{"codex/work/credit-1/attempt-1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &transportQuota{outcome: service.LimitResetUsed, useErr: test.useErr, resets: []quota.AccountResets{{
				Provider: "codex", AccountID: "work",
				LimitResets: service.LimitResets{Available: 1, Items: []service.LimitReset{{ID: "credit-1", ExpiresAt: 9000}}},
			}}}
			mux := http.NewServeMux()
			transport.New(transport.Services{Quota: fake}, transport.Config{}).RegisterRoutes(mux)
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			if test.caller != nil {
				request = request.WithContext(coretransport.WithCaller(request.Context(), *test.caller))
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != test.status || response.Body.String() != test.want+"\n" {
				t.Fatalf("response = %d %s; want %d %s", response.Code, response.Body, test.status, test.want)
			}
			if !reflect.DeepEqual(fake.used, test.used) || [2]int{fake.refreshes, fake.resetRefreshes} != test.refreshes {
				t.Fatalf("used = %v, refreshes = %d and %d", fake.used, fake.refreshes, fake.resetRefreshes)
			}
		})
	}
}
