package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/transport"
)

const otherProject = vault.ProjectID("aaaaaaaaaaa2")

func hetznerToken() string    { return strings.Repeat("h3", 32) }
func cloudflareToken() string { return "cf-" + strings.Repeat("x7", 20) }

// readable gives the project secrets that agents can read.
func (f *fixture) readable(id project.ID, pairs ...string) {
	secrets := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		secrets[pairs[i]] = pairs[i+1]
	}
	f.directory.readable[id] = secrets
}

func (f *fixture) move(t *testing.T) {
	t.Helper()
	if err := f.MoveReadable(context.Background()); err != nil {
		t.Fatalf("move: %v", err)
	}
}

func (f *fixture) protectedKeys(t *testing.T, id vault.ProjectID) string {
	t.Helper()
	secrets, err := f.List(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, secret := range secrets {
		keys = append(keys, secret.Key)
	}
	return strings.Join(keys, " ")
}

func TestKnownSecretsMoveAndKeepWorking(t *testing.T) {
	f := newFixture(t)
	f.readable(projectID, "HETZNER_API_TOKEN", hetznerToken(), "CLOUDFLARE_API_TOKEN", cloudflareToken(),
		"CLOUDFLARE_ACCOUNT_ID", "0123456789abcdef0123456789abcdef", "SSH_KEY", "-----BEGIN KEY-----\nabc\n-----END KEY-----",
		"DATABASE_URL", "postgres://user:password@localhost/db", "OPENAI_API_KEY", "sk-"+strings.Repeat("a", 40))
	f.move(t)

	if got := f.protectedKeys(t, projectID); got != "CLOUDFLARE_API_TOKEN HETZNER_API_TOKEN" {
		t.Fatalf("moved %q", got)
	}
	left := f.directory.readable[projectID]
	if len(left) != 4 || left["SSH_KEY"] == "" || left["DATABASE_URL"] == "" || left["OPENAI_API_KEY"] == "" || left["CLOUDFLARE_ACCOUNT_ID"] == "" {
		t.Fatalf("still readable: %d secrets", len(left))
	}
	// Terminals, services and setup find them under the names they know.
	variables, err := f.Environment(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range variables {
		if strings.Contains(value, hetznerToken()) || strings.Contains(value, cloudflareToken()) {
			t.Fatalf("%s holds the value", name)
		}
	}
	for variable, want := range map[string][2]string{
		"HCLOUD_ENDPOINT":         {"HETZNER_API_TOKEN", "https://api.hetzner.cloud/v1/servers " + hetznerToken()},
		"CLOUDFLARE_API_BASE_URL": {"CLOUDFLARE_API_TOKEN", "https://api.cloudflare.com/client/v4/servers " + cloudflareToken()},
	} {
		if _, err := f.send(tokenIn(t, variables[variable]), want[0], "DELETE", "/servers"); err != nil {
			t.Fatalf("%s = %v", variable, err)
		}
		sent := f.site.last(t)
		if got := sent.URL.String() + " " + strings.TrimPrefix(sent.Header.Get("Authorization"), "Bearer "); got != want[1] {
			t.Errorf("%s reached another site or login", variable)
		}
	}
	raw, err := os.ReadFile(filepath.Join(f.dataDir, "vault", "state.json"))
	if err != nil || strings.Contains(string(raw), hetznerToken()) {
		t.Fatalf("record of the move: %v", err)
	}
	if f.audit.count(coreaudit.ActionProjectProtectedSecretSet) != 2 {
		t.Error("the move was not recorded")
	}
}

func TestTheMoveHappensOnce(t *testing.T) {
	f := newFixture(t)
	f.move(t)
	if len(f.directory.probed) != 0 {
		t.Error("a container was asked although nothing had to move")
	}
	// Somebody then decides that agents should read this one.
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.Service = f.open(t)
	f.move(t)
	if got := f.protectedKeys(t, projectID); got != "" {
		t.Fatalf("a later secret moved: %q", got)
	}
}

func TestSecretsThatWouldBreakStayReadable(t *testing.T) {
	for name, prepare := range map[string]func(*fixture){
		"setup.sh calls the site itself": func(f *fixture) {
			f.directory.setup = `curl -H "Authorization: Bearer $HCLOUD_TOKEN" https://api.hetzner.cloud/v1/servers`
		},
		"its tools already use an address": func(f *fixture) {
			f.directory.readable[projectID]["HCLOUD_ENDPOINT"] = "https://proxy.example.com/v1"
		},
		"it is for another Hetzner service": func(f *fixture) {
			f.readable(projectID, "HETZNER_API_TOKEN", strings.Repeat("d", 32))
		},
		"it is empty": func(f *fixture) { f.readable(projectID, "HCLOUD_TOKEN", "") },
		"the vault has another secret for it": func(f *fixture) {
			input := bearer("GET /**")
			input.AddressVariable = "HCLOUD_ENDPOINT"
			f.save(t, "MINE", input)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
			prepare(f)
			before := f.protectedKeys(t, projectID)
			f.move(t)
			if got := f.protectedKeys(t, projectID); got != before || len(f.directory.replaced) != 0 {
				t.Fatalf("protected %q, replaced %v", got, f.directory.replaced)
			}
		})
	}
}

func TestOfTwoSecretsForOneServiceTheOneItsToolsReadMoves(t *testing.T) {
	f := newFixture(t)
	f.readable(projectID, "HETZNER_API_TOKEN", hetznerToken(), "HCLOUD_TOKEN", strings.Repeat("p", 64))
	f.move(t)
	if got := f.protectedKeys(t, projectID); got != "HCLOUD_TOKEN" || f.directory.readable[projectID]["HETZNER_API_TOKEN"] == "" {
		t.Fatalf("moved %q", got)
	}
}

func TestNothingMovesWhileContainersCannotReachTheGateway(t *testing.T) {
	for name, prepare := range map[string]func(*fixture){
		"the request arrives from elsewhere": func(f *fixture) {
			f.directory.arrive = func(url string) { f.arriveFrom(url, "203.0.113.9") }
		},
		"the container only says it arrived": func(f *fixture) { f.directory.arrive = nil },
		"the request does not arrive": func(f *fixture) {
			f.directory.arrive, f.directory.probeErr = nil, errors.New("timeout")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
			works := f.directory.arrive
			prepare(f)
			if err := f.MoveReadable(context.Background()); !errors.Is(err, vault.ErrUnreachable) {
				t.Fatalf("move = %v", err)
			}
			if f.protectedKeys(t, projectID) != "" || f.directory.readable[projectID]["HCLOUD_TOKEN"] == "" {
				t.Fatal("the secret moved anyway")
			}
			// It is tried again, and then works. What was added meanwhile is
			// not part of it.
			f.directory.readable[projectID]["CLOUDFLARE_API_TOKEN"] = cloudflareToken()
			f.directory.arrive, f.directory.probeErr = works, nil
			f.move(t)
			if got := f.protectedKeys(t, projectID); got != "HCLOUD_TOKEN" {
				t.Fatalf("the second time %q moved", got)
			}
		})
	}
}

func TestAStoppedProjectMovesWhenItRuns(t *testing.T) {
	f := newFixture(t)
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.directory.projects[0].Status = project.StatusStopped
	f.move(t)
	if f.protectedKeys(t, projectID) != "" || len(f.directory.probed) != 0 {
		t.Fatal("the secret of a stopped project moved")
	}
	f.directory.projects[0].Status = project.StatusRunning
	f.move(t)
	if f.protectedKeys(t, projectID) != "HCLOUD_TOKEN" {
		t.Fatal("the secret did not move once the project ran")
	}
}

func TestOneContainerDoesNotVouchForAnother(t *testing.T) {
	f := newFixture(t)
	f.directory.projects = append(f.directory.projects, project.Meta{ID: otherProject, Status: project.StatusRunning})
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.readable(otherProject, "HCLOUD_TOKEN", hetznerToken())
	// An agent sends the request of its own container another way.
	f.directory.arrive = func(url string) {
		if strings.Contains(url, string(projectID)) {
			f.arriveFrom(url, container)
		} else {
			f.arriveFrom(url, "203.0.113.9")
		}
	}
	if err := f.MoveReadable(context.Background()); !errors.Is(err, vault.ErrUnreachable) {
		t.Fatalf("move = %v", err)
	}
	if f.protectedKeys(t, projectID) != "HCLOUD_TOKEN" || f.protectedKeys(t, otherProject) != "" {
		t.Fatalf("moved %q and %q", f.protectedKeys(t, projectID), f.protectedKeys(t, otherProject))
	}
}

func TestNothingMovesWithoutTheKeyTheServerKnows(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TOKEN", bearer("GET /**"))
	if err := f.UpdateContainers(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	key, err := os.ReadFile(f.keyPath)
	if err != nil {
		t.Fatal(err)
	}
	// While the server runs, and after a restart.
	for range 2 {
		if err := os.Remove(f.keyPath); err != nil {
			t.Fatal(err)
		}
		if err := f.MoveReadable(context.Background()); !errors.Is(err, vault.ErrUnreadable) {
			t.Fatalf("move without the key = %v", err)
		}
		if _, err := os.Stat(f.keyPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("the move made a second key")
		}
		if err := os.WriteFile(f.keyPath, []byte(strings.Repeat("A", 43)+"=\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := f.MoveReadable(context.Background()); !errors.Is(err, vault.ErrOtherKey) {
			t.Fatalf("move under another key = %v", err)
		}
		f.Service = f.open(t)
	}
	// Nor once the server has taken note of the other key.
	if err := f.UpdateContainers(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := f.MoveReadable(context.Background()); !errors.Is(err, vault.ErrOtherKey) {
		t.Fatalf("move under the key the server got used to = %v", err)
	}
	if f.directory.readable[projectID]["HCLOUD_TOKEN"] == "" {
		t.Fatal("the readable copy is gone")
	}
	if err := os.WriteFile(f.keyPath, key, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.UpdateContainers(context.Background()); err != nil {
		t.Fatal(err)
	}
	// It goes missing again in the middle of the move.
	f.directory.beforeMove = func() { _ = os.Remove(f.keyPath) }
	if err := f.MoveReadable(context.Background()); !errors.Is(err, vault.ErrUnreadable) || f.directory.readable[projectID]["HCLOUD_TOKEN"] == "" {
		t.Fatalf("move when the key goes missing = %v", err)
	}
	f.directory.beforeMove = nil
	if err := os.WriteFile(f.keyPath, key, 0o600); err != nil {
		t.Fatal(err)
	}
	f.move(t)
	if got := f.protectedKeys(t, projectID); got != "HCLOUD_TOKEN TOKEN" {
		t.Fatalf("with the key back %q is protected", got)
	}
}

func TestTheMoveUsesWhatIsThereWhenItHappens(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*fixture)
		moved  string
	}{
		"somebody saved a new value":  {func(f *fixture) { f.directory.readable[projectID]["HCLOUD_TOKEN"] = strings.Repeat("n", 64) }, "HCLOUD_TOKEN"},
		"somebody deleted it":         {func(f *fixture) { delete(f.directory.readable[projectID], "HCLOUD_TOKEN") }, ""},
		"setup.sh now calls the site": {func(f *fixture) { f.directory.setup = "curl https://api.hetzner.cloud/v1" }, ""},
		"setup.sh became unreadable":  {func(f *fixture) { f.setupErr = errors.New("too large") }, ""},
		"somebody added another":      {func(f *fixture) { f.directory.readable[projectID]["CF_API_TOKEN"] = cloudflareToken() }, "HCLOUD_TOKEN"},
		"the project is gone":         {func(f *fixture) { f.directory.deleted[projectID] = true }, ""},
		"somebody protected one for it": {func(f *fixture) {
			input := bearer("GET /**")
			input.AddressVariable = "HCLOUD_ENDPOINT"
			_, _ = f.Save(context.Background(), projectID, "MINE", input, member)
		}, "MINE"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
			f.directory.beforeMove = func() { test.change(f) }
			f.move(t)
			if got := f.protectedKeys(t, projectID); got != test.moved {
				t.Fatalf("protected %q, want %q", got, test.moved)
			}
			if test.moved != "HCLOUD_TOKEN" {
				return
			}
			if _, err := f.send(f.lasting(t, "HCLOUD_ENDPOINT"), "HCLOUD_TOKEN", "GET", "/servers"); err != nil {
				t.Fatal(err)
			}
			if got := f.site.last(t).Header.Get("Authorization"); name == "somebody saved a new value" && got != "Bearer "+strings.Repeat("n", 64) {
				t.Fatal("the site got the old value")
			}
		})
	}
}

func TestASettingSomebodySavedIsNeverOverwritten(t *testing.T) {
	f := newFixture(t)
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	// The same settings the move would use, saved in the last moment.
	f.directory.beforeMove = func() {
		_, err := f.Save(context.Background(), projectID, "HCLOUD_TOKEN", service.Input{
			Value: strings.Repeat("n", 64), BaseURL: "https://api.hetzner.cloud/v1", Auth: vault.Auth{Type: vault.AuthBearer},
			Rules: []string{"GET /**"}, AddressVariable: "HCLOUD_ENDPOINT", OutsideRuns: true,
		}, member)
		if err != nil {
			t.Fatal(err)
		}
	}
	f.move(t)
	secrets, err := f.List(context.Background(), projectID)
	if err != nil || len(secrets) != 1 || secrets[0].UpdatedBy != member || secrets[0].Rules[0] != "GET /**" {
		t.Fatalf("protected = %+v, %v", secrets, err)
	}
	if f.directory.readable[projectID]["HCLOUD_TOKEN"] == "" {
		t.Fatal("the readable copy is gone although it did not move")
	}
}

func TestTheProbeProvesTheWholeWay(t *testing.T) {
	f := newFixture(t)
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.move(t)
	if len(f.directory.probed) != 1 {
		t.Fatalf("%d probes", len(f.directory.probed))
	}
	token := tokenIn(t, f.directory.probed[0])
	recorded := len(f.audit.entries)
	if _, err := f.send(token, "", "GET", ""); !errors.Is(err, vault.ErrNotFound) {
		t.Errorf("from the container = %v", err)
	}
	if _, err := f.send(token, "", "GET", "", from("10.10.0.8")); !errors.Is(err, vault.ErrInvalidGrant) {
		t.Errorf("from elsewhere = %v", err)
	}
	if len(f.audit.entries) != recorded || len(f.site.requests) != 0 {
		t.Error("a probe was recorded or sent on")
	}
}

func TestAnInterruptedMoveIsFinishedLater(t *testing.T) {
	f := newFixture(t)
	f.directory.projects = append(f.directory.projects, project.Meta{ID: otherProject, Status: project.StatusRunning})
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.readable(otherProject, "CLOUDFLARE_API_TOKEN", cloudflareToken())
	broken := errors.New("the container did not answer")
	f.directory.replaceErrs[projectID] = broken
	if err := f.MoveReadable(context.Background()); !errors.Is(err, broken) {
		t.Fatalf("move = %v", err)
	}
	if f.directory.readable[projectID]["HCLOUD_TOKEN"] == "" {
		t.Fatal("the readable copy is gone although its placeholder is not in place")
	}
	// One project in trouble does not hold up the other, and does not keep
	// the move open for what somebody adds there later.
	if len(f.directory.readable[otherProject]) != 0 {
		t.Fatal("the other project did not move")
	}
	f.readable(otherProject, "HCLOUD_TOKEN", hetznerToken())
	delete(f.directory.replaceErrs, projectID)
	f.Service = f.open(t)
	f.move(t)
	if len(f.directory.readable[projectID]) != 0 || len(f.directory.readable[otherProject]) != 1 {
		t.Fatalf("left readable: %d and %d", len(f.directory.readable[projectID]), len(f.directory.readable[otherProject]))
	}
	notices, err := f.Notice(context.Background(), "admin@example.com")
	if err != nil || len(notices) != 2 || strings.Join(notices[0].Keys, " ") != "HCLOUD_TOKEN" || strings.Join(notices[1].Keys, " ") != "CLOUDFLARE_API_TOKEN" {
		t.Fatalf("notices = %v, %v", notices, err)
	}
}

func TestTheNoticeListsWhatToReplaceUntilItIs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken(), "CLOUDFLARE_API_TOKEN", cloudflareToken())
	f.move(t)
	keys := func(email string) string {
		t.Helper()
		notices, err := f.Notice(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if len(notices) == 0 {
			return ""
		}
		return notices[0].Name + ": " + strings.Join(notices[0].Keys, " ")
	}
	if got := keys(member); got != "Project 1: CLOUDFLARE_API_TOKEN HCLOUD_TOKEN" {
		t.Fatalf("a member sees %q", got)
	}
	if got := keys("outsider@example.com") + keys("nobody@example.com") + keys(""); got != "" {
		t.Fatalf("others see %q", got)
	}
	f.permissions.denied = true
	if got := keys(member); got != "" {
		t.Fatalf("someone who may not manage secrets sees %q", got)
	}
	f.permissions.denied = false

	// Other changes leave the old value in use.
	secrets, err := f.List(ctx, projectID)
	if err != nil {
		t.Fatal(err)
	}
	input := outside("GET /**")
	input.Value, input.BaseURL, input.AddressVariable = "", secrets[1].BaseURL, secrets[1].AddressVariable
	f.save(t, "HCLOUD_TOKEN", input)
	if got := keys(member); !strings.Contains(got, "HCLOUD_TOKEN") {
		t.Fatalf("after changing its rules the notice is %q", got)
	}
	input.Value = strings.Repeat("n", 64)
	f.save(t, "HCLOUD_TOKEN", input)
	if got := keys(member); got != "Project 1: CLOUDFLARE_API_TOKEN" {
		t.Fatalf("after replacing one the notice is %q", got)
	}

	// Closing it is for one user, whatever the case of their address.
	if err := f.Dismiss(strings.ToUpper(member)); err != nil {
		t.Fatal(err)
	}
	if got := keys(member); got != "" {
		t.Fatalf("after closing it the notice is %q", got)
	}
	if got := keys("admin@example.com"); got == "" {
		t.Fatal("closing it hid it from everyone")
	}
	if err := f.Delete(ctx, projectID, "CLOUDFLARE_API_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if got := keys("admin@example.com"); got != "" {
		t.Fatalf("after deleting the last one the notice is %q", got)
	}
}

func TestADeletedProjectLeavesNoNotice(t *testing.T) {
	f := newFixture(t)
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.move(t)
	if err := f.DeleteProject(context.Background(), projectID); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(f.dataDir, "vault", "state.json"))
	if err != nil || strings.Contains(string(raw), string(projectID)) {
		t.Fatalf("record after deleting the project: %s, %v", raw, err)
	}
}

func TestNoticeRoute(t *testing.T) {
	f := newFixture(t)
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.move(t)
	mux := http.NewServeMux()
	transport.New(f.Service).RegisterRoutes(mux)
	call := func(method, email string) (int, string) {
		request := httptest.NewRequest(method, vault.NoticeRoute, nil)
		if email != "" {
			request = request.WithContext(coretransport.WithCaller(request.Context(), coreaccess.Caller{Email: email}))
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response.Code, strings.TrimSpace(response.Body.String())
	}
	const listed = `{"projects":[{"projectId":"aaaaaaaaaaa1","name":"Project 1","keys":["HCLOUD_TOKEN"]}]}`
	for _, step := range []struct {
		method, email string
		status        int
		body          string
	}{
		{http.MethodGet, "", http.StatusUnauthorized, ""},
		{http.MethodDelete, "", http.StatusUnauthorized, ""},
		{http.MethodPost, member, http.StatusMethodNotAllowed, ""},
		{http.MethodGet, member, http.StatusOK, listed},
		{http.MethodDelete, member, http.StatusOK, `{"ok":true}`},
		{http.MethodGet, member, http.StatusOK, `{"projects":[]}`},
		{http.MethodGet, "admin@example.com", http.StatusOK, listed},
	} {
		if status, body := call(step.method, step.email); status != step.status || step.body != "" && body != step.body {
			t.Errorf("%s as %q = %d %s", step.method, step.email, status, body)
		}
	}
}

func TestAKeyMovedLaterOpensTheNoticeAgain(t *testing.T) {
	f := newFixture(t)
	f.directory.projects = append(f.directory.projects, project.Meta{ID: otherProject, Status: project.StatusRunning})
	f.readable(projectID, "HCLOUD_TOKEN", hetznerToken())
	f.readable(otherProject, "CLOUDFLARE_API_TOKEN", cloudflareToken())
	f.directory.lockErrs[otherProject] = errors.New("busy")
	const admin = "admin@example.com"
	notices := func() (count int) {
		t.Helper()
		listed, err := f.Notice(context.Background(), admin)
		if err != nil {
			t.Fatal(err)
		}
		return len(listed)
	}
	if err := f.MoveReadable(context.Background()); err == nil || notices() != 1 {
		t.Fatalf("the first move = %v with %d notices", err, notices())
	}
	if err := f.Dismiss(admin); err != nil || notices() != 0 {
		t.Fatalf("closing it = %v with %d notices", err, notices())
	}
	delete(f.directory.lockErrs, otherProject)
	f.move(t)
	if notices() != 2 {
		t.Fatalf("%d notices after another key moved", notices())
	}
}
