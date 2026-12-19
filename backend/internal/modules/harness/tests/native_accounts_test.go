package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/builtin"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// nativeProjects gives each project a separate simulated container.
type nativeProjects struct{ codexFakeCodexProjects }

func (nativeProjects) Get(_ context.Context, id service.ProjectID) (service.Project, error) {
	return service.Project{ID: id, ContainerName: string(id), Status: service.ProjectStatusRunning}, nil
}

// nativeFiles mirrors exactly what the runner sends to each project.
type nativeFiles struct{ root string }

func (f nativeFiles) Ensure(_ context.Context, container string, spec provisioning.CredentialSpec) error {
	for _, file := range spec.Files {
		b, err := os.ReadFile(file.HostPath)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), "private-refresh") {
			return errors.New("refresh token left manager")
		}
		dest := filepath.Join(f.root, container, file.ContainerPath)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(dest, b, 0600); err != nil {
			return err
		}
	}
	return nil
}

func (nativeFiles) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return errors.New("unexpected login copy-back")
}

// nativeExchange simulates a rotating grant without making any network calls.
type nativeExchange struct{ calls atomic.Int32 }

func (e *nativeExchange) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.String() != "https://auth.openai.com/oauth/token" || r.Method != "POST" || r.PostFormValue("refresh_token") != "private-refresh-original" || e.calls.Add(1) != 1 {
		return nil, errors.New("unexpected exchange")
	}
	body := fmt.Sprintf(`{"access_token":%q,"refresh_token":"private-refresh-next","expires_in":3600}`, nativeToken("iris", "renewed"))
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func nativeToken(id, suffix string) string {
	claims := fmt.Sprintf(`{"https://api.openai.com/auth":{"chatgpt_account_id":%q}}`, id)
	return "demo." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + "." + suffix
}

// Both probes include an unrelated model to exercise the vendor filter.
const nativeProbe = `#!/bin/sh
set -eu
test -z "${OPENAI_API_KEY:-}" || exit 11
case "$1" in
  models)
    file="$XDG_DATA_HOME/opencode/auth.json"
    grep -q private-refresh "$file" && exit 13
    test "$2" = --standalone && test -s "$file" || exit 14
    printf '%s\n' openai/model anthropic/model google/model other/model ;;
  --mode)
    file="$PI_CODING_AGENT_DIR/auth.json"
    grep -q private-refresh "$file" && exit 13
    read -r query
    echo '{"type":"response","command":"get_available_models","success":true,"data":{"models":[{"provider":"openai-codex","id":"model"},{"provider":"anthropic","id":"model"},{"provider":"google","id":"model"},{"provider":"other","id":"model"}]}}' ;;
  *) exit 15 ;;
esac
`

// Each CLI waits for the test to see every active turn before it replies.
// The script reads only the credential in its actual launch directory.
const nativeCLI = `#!/bin/sh
set -eu
case "$*" in
  *" opencode acp"*|*" pi --mode rpc"*|*" dsh --profile "*) ;;
  *) exit 0 ;;
esac
for arg do
 case "$arg" in
  one|two) box=$arg ;;
  XDG_DATA_HOME=*) dir=${arg#*=}; file=opencode/auth.json ;;
  PI_CODING_AGENT_DIR=*) dir=${arg#*=}; file=auth.json ;;
  DSH_HOME=*) dir=${arg#*=} ;;
  DEEPSEEK_API_KEY=synthetic-*) user=${arg#*synthetic-} ;;
 esac
done
if [ -n "${file:-}" ]; then
 case "$(cat "$SIM_DIR/$box$dir/$file")" in
  *private-refresh*) exit 15 ;;
  *renewed*) user=iris ;;
  *synthetic-bob*) user=bob ;;
  *) exit 16 ;;
 esac
fi
printf '%s %s %s\n' "$box" "$user" "$dir" >> "$SIM_DIR/starts"
while [ ! -f "$SIM_DIR/go" ]; do sleep .02; done
case "$*" in
 *" pi --mode rpc"*) case "$*" in *" --models "*"/*"*) ;; *) exit 17 ;; esac ;;
esac
case "$*" in
 *" dsh --profile "*)
   cat >/dev/null
   echo '{"type":"session","sessionId":"s"}'
   echo '{"type":"status","phase":"turn_start"}'
   echo '{"type":"final","sessionId":"s","reason":{"kind":"completed"},"text":"'"$user"'"}' ;;
 *" opencode acp"*)
   read -r line; echo '{"id":"initialize","result":{"protocolVersion":1}}'
   read -r line; echo '{"id":"session/new","result":{"sessionId":"s"}}'
   read -r line; echo '{"id":"session/set_mode","result":{}}'
   read -r line; echo '{"id":"session/set_config_option","result":{}}'
   read -r line; echo '{"method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"'"$user"'"}}}}'
   echo '{"id":"session/prompt","result":{"stopReason":"end_turn"}}' ;;
 *" pi --mode rpc"*)
   read -r line; echo '{"type":"response","command":"get_state","success":true,"data":{"sessionId":"s"}}'
   read -r line; echo '{"type":"response","command":"set_model","success":true}'
   read -r line; echo '{"type":"response","command":"prompt","success":true,"data":{"disposition":"started"}}'
   echo '{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"'"$user"'"}}'
   echo '{"type":"agent_settled","aborted":false}' ;;
esac
`

func TestNativeAssignedAccounts(t *testing.T) {
	for _, p := range []service.ProviderID{service.ProviderOpenCode, service.ProviderPi, service.ProviderDeepSeek} {
		t.Run(string(p), func(t *testing.T) { testNativeAssignments(t, p) })
	}
}

func testNativeAssignments(t *testing.T, p service.ProviderID) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("SIM_DIR", root)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(root, "lxc"), []byte(nativeCLI), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "unrelated")
	for _, name := range []string{"pi", "opencode"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(nativeProbe), 0700); err != nil {
			t.Fatal(err)
		}
	}
	exchange := &nativeExchange{}
	previous := http.DefaultTransport
	http.DefaultTransport = exchange
	t.Cleanup(func() { http.DefaultTransport = previous })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	users := assignmentUsers{"iris@example.test": 1, "bob@example.test": 2}
	iris := coreaccess.ContextWithActor(ctx, coreaccess.UserActor("iris@example.test"))
	bob := coreaccess.ContextWithActor(ctx, coreaccess.UserActor("bob@example.test"))
	if p == service.ProviderDeepSeek {
		keys := auth.AccountSet{ActiveAccountID: "work", Accounts: []auth.AccountRecord{
			{ID: "work", Label: "Work", Credential: json.RawMessage(`"synthetic-iris"`)},
			{ID: "home", Label: "Home", Credential: json.RawMessage(`"synthetic-bob"`)},
		}}
		if err := auth.OpenCredentials(root).SaveHarnessAccounts(ctx, p, keys); err != nil {
			t.Fatal(err)
		}
	}
	owners, err := auth.OpenOwnership(root, users, users, nil)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := builtin.NewCatalogFor(service.HostEnvironment{Home: root, Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	containers := codexContainerDependencies(nil)
	containers.Credentials = nativeFiles{root}
	rt, err := cat.Build(module.BuildDependencies{AccountAuthorizer: owners, Accounts: auth.NewAccountVault(owners, owners), APIKeys: owners, Projects: nativeProjects{}, Containers: containers, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	accounts := accountaccess.New(owners, rt.Bindings())
	provider := rt.Lookup(p)
	vendor := "openai"
	if p == service.ProviderPi {
		vendor = "openai-codex"
	}
	binding, _ := rt.AuthBinding(p)
	if p != service.ProviderDeepSeek {
		token := fmt.Sprintf(`{%q:{"type":"oauth","access":%q,"expires":1,"refresh":"private-refresh-original"}}`, vendor, nativeToken("iris", "expired"))
		if err := binding.SetAPIKeyAccount(bob, "Work", "", token); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatal("non-admin import", err)
		}
		for _, bad := range []string{`{"a":{"type":"api","key":"x"},"b":{"type":"api","key":"y"}}`, "x:!command", "x:$KEY", `{"other":{"type":"oauth","access":"demo","refresh":"bad"}}`} {
			if err := binding.SetAPIKeyAccount(iris, "Bad", "", bad); !errors.Is(err, auth.ErrInvalidImport) {
				t.Fatal("bad input accepted", err)
			}
		}
		if err := binding.SetAPIKeyAccount(iris, "Work", "", token); err != nil {
			t.Fatal(err)
		}
		if err := binding.SetAPIKeyAccount(iris, "Duplicate", "", token); !errors.Is(err, auth.ErrDuplicateLogin) {
			t.Fatal("duplicate account", err)
		}
		if err := binding.SetAPIKeyAccount(iris, "Home", "", "anthropic:synthetic-bob"); err != nil {
			t.Fatal(err)
		}
		if err := binding.SetAPIKeyAccount(iris, "Extra", "", "google:synthetic-other"); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(binding.Snapshot())
		if strings.Contains(string(b), "synthetic") || strings.Contains(string(b), "private-refresh") {
			t.Fatal("snapshot leaked a secret")
		}
	}
	if _, err := accounts.Resolve(iris, p, ""); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("unassigned admin access", err)
	}
	state, err := owners.Assignments(iris)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, a := range state.Accounts {
		if a.Provider == p {
			ids[a.Label] = a.AccountID
		}
	}
	prefix := string(p) + ":"
	grants := []string{prefix + ids["Work"]}
	if p != service.ProviderDeepSeek {
		grants = append(grants, prefix+ids["Extra"])
		if err := binding.SetAPIKeyAccount(iris, "Work", ids["Work"], "google:unrelated"); !errors.Is(err, auth.ErrAccountIdentityMismatch) {
			t.Fatal("replaced account identity", err)
		}
	}
	state, err = owners.Assign(iris, "iris@example.test", state.Revision, grants)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owners.Assign(iris, "bob@example.test", state.Revision, []string{prefix + ids["Work"]}); !errors.Is(err, auth.ErrAssignmentConflict) {
		t.Fatal("duplicate owner", err)
	}
	state, err = owners.Assign(iris, "bob@example.test", state.Revision, []string{prefix + ids["Home"]})
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.Run(bob, service.RunRequest{ProjectID: "one", AccountID: ids["Work"]}, nil); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("cross-owner execution", err)
	}
	if p != service.ProviderDeepSeek {
		if err := provider.Run(bob, service.RunRequest{ProjectID: "one", Model: "other/model"}, nil); err == nil {
			t.Fatal("cross-vendor model accepted")
		}
	}
	done := make(chan error, 4)
	var turns sync.WaitGroup
	defer func() { cancel(); turns.Wait() }()
	for i, u := range []struct {
		ctx                   context.Context
		user, project, vendor string
	}{{iris, "iris", "one", vendor}, {iris, "iris", "one", vendor}, {iris, "iris", "two", vendor}, {bob, "bob", "one", "anthropic"}} {
		turns.Go(func() {
			var text strings.Builder
			req := service.RunRequest{Provider: p, ProjectID: u.project, ConversationID: fmt.Sprint(i), Prompt: "test"}
			if p != service.ProviderDeepSeek {
				if u.user == "iris" {
					req.AccountID = ids["Work"]
				}
				req.Model = u.vendor + "/model"
			}
			err := provider.Run(u.ctx, req, func(e service.Event) {
				if e.Type == service.EventAssistantTextDelta {
					text.WriteString(e.Text)
				}
			})
			if err == nil && text.String() != u.user {
				err = fmt.Errorf("expected %s, got %q", u.user, text.String())
			}
			done <- err
		})
	}
	homes := map[string]string{}
	for {
		starts, _ := os.ReadFile(filepath.Join(root, "starts"))
		if strings.Count(string(starts), "\n") == 4 {
			for _, line := range strings.Split(strings.TrimSpace(string(starts)), "\n") {
				f := strings.Fields(line)
				if len(f) != 3 || !strings.Contains(f[2], "/run-accounts/project-") {
					t.Fatal("unscoped launch", line)
				}
				key := f[0] + "/" + f[1]
				for k, home := range homes {
					if (k == key) != (home == f[2]) {
						t.Fatal("wrong home reuse", k, key)
					}
				}
				homes[key] = f[2]
			}
			break
		}
		select {
		case err := <-done:
			t.Fatal("early exit", err, string(starts))
		case <-time.After(10 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal("turns did not overlap", string(starts))
		}
	}
	if len(homes) != 3 {
		t.Fatal("expected three homes", homes)
	}
	if p != service.ProviderDeepSeek {
		for _, check := range []struct {
			ctx     context.Context
			vendors []string
		}{{iris, []string{vendor, "google"}}, {bob, []string{"anthropic"}}} {
			caps, err := provider.Capabilities(check.ctx, service.CapabilityRequest{ContainerName: "one"})
			if err != nil || len(caps.Models) != len(check.vendors)+1 || caps.Source != service.CapabilitySourceLive {
				t.Fatal("live discovery during active chats", caps.Models, err)
			}
			models := map[string]bool{}
			for _, model := range caps.Models {
				models[model.ID] = true
			}
			for _, want := range check.vendors {
				if !models[want+"/model"] {
					t.Fatal("missing assigned catalog", want, models)
				}
			}
		}
	}
	if err := os.WriteFile(filepath.Join(root, "go"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if p != service.ProviderDeepSeek {
		saved, err := owners.HarnessAccounts(ctx, p)
		record, _ := saved.Find(ids["Work"])
		if err != nil || exchange.calls.Load() != 1 || !strings.Contains(string(record.Credential), "private-refresh-next") {
			t.Fatal("rotation did not commit exactly once", err)
		}
	}
	// A later owner of the same credential must get a fresh session store.
	state, err = owners.Assign(iris, "bob@example.test", state.Revision, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owners.Assign(iris, "iris@example.test", state.Revision, append(grants, prefix+ids["Home"])); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.Resolve(bob, p, ids["Home"]); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("former owner kept access", err)
	}
	req := service.RunRequest{Provider: p, ProjectID: "one", ConversationID: "new-owner", AccountID: ids["Home"], Prompt: "test"}
	if p != service.ProviderDeepSeek {
		req.Model = "anthropic/model"
	}
	if err := provider.Run(iris, req, nil); err != nil {
		t.Fatal(err)
	}
	starts, err := os.ReadFile(filepath.Join(root, "starts"))
	if err != nil || strings.Count(string(starts), "\n") != 5 || strings.Count(string(starts), homes["one/bob"]) != 1 {
		t.Fatal("reassigned credential reused its former home", err)
	}
}
