package tests

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/textproto"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

const (
	projectID = vault.ProjectID("aaaaaaaaaaa1")
	member    = "member@example.com"
	secret    = "s3cr3t/value+with=signs"
	container = "10.10.0.7"
)

// directory is the project and user directory the vault asks.
type directory struct {
	members, admins, registered map[string]bool
	plain                       map[string]bool
	deleted                     map[project.ID]bool

	// projects, readable and setup are what the one-time move finds.
	projects []project.Meta
	readable map[project.ID]map[string]string
	setup    string
	// addresses are those of the project's container.
	addresses []string
	lookups   int
	// probed are the addresses a container was asked to request. arrive makes
	// the request, as the container's network does.
	probed   []string
	arrive   func(url string)
	probeErr error
	// refreshed are the stale names of each refresh, by project, and replaced
	// the secrets whose readable copies were removed.
	refreshed   []string
	replaced    []string
	refreshErrs map[project.ID]error
	replaceErrs map[project.ID]error
	lockErrs    map[project.ID]error
	// stop keeps a refresh from happening, as when the server stops before it.
	stop bool
	// duringRefresh is what happens while a refresh is under way.
	duringRefresh func()
	// environment is what the project service asks for on a refresh.
	environment func(context.Context, project.ID) (map[string]string, error)
	// beforeMove is what happens right before a project's secrets are locked.
	beforeMove func()
}

func (d *directory) Get(_ context.Context, id project.ID) (project.Meta, error) {
	if id != projectID && id != "aaaaaaaaaaa2" || d.deleted[id] {
		return project.Meta{}, project.ErrNotFound
	}
	meta := project.Meta{ID: id, Name: "Project " + string(id[len(id)-1:])}
	for _, listed := range d.projects {
		if listed.ID == id {
			meta.Status, meta.Cwd = listed.Status, listed.Cwd
		}
	}
	return meta, nil
}

func (d *directory) HasAccess(_ context.Context, id project.ID, email string) (bool, error) {
	return id == projectID && d.members[email], nil
}

func (d *directory) HasSecret(_ context.Context, _ project.ID, key string) (bool, error) {
	return d.plain[key], nil
}

func (d *directory) RefreshEnvironment(ctx context.Context, id project.ID, stale []string) error {
	if d.stop {
		panic("the server stops here")
	}
	if d.duringRefresh != nil {
		d.duringRefresh()
	}
	if err := d.refreshErrs[id]; err != nil {
		return err
	}
	if _, err := d.environment(ctx, id); err != nil {
		return err
	}
	stale = slices.Clone(stale)
	slices.Sort(stale)
	d.refreshed = append(d.refreshed, string(id[len(id)-1:])+":"+strings.Join(stale, " "))
	return nil
}

func (d *directory) ContainerAddresses(context.Context, project.ID) ([]string, error) {
	d.lookups++
	return d.addresses, nil
}

func (d *directory) List(context.Context) ([]project.Meta, error) { return d.projects, nil }

func (d *directory) ReadableSecrets(_ context.Context, id project.ID) ([]project.Secret, error) {
	var secrets []project.Secret
	for key, value := range d.readable[id] {
		secrets = append(secrets, project.Secret{Key: key, Value: value})
	}
	return secrets, nil
}

func (d *directory) MoveSecrets(ctx context.Context, id project.ID, protect func([]project.Secret) ([]string, error)) error {
	if d.beforeMove != nil {
		d.beforeMove()
	}
	if err := d.lockErrs[id]; err != nil {
		return err
	}
	if _, err := d.Get(ctx, id); err != nil {
		return err
	}
	readable, _ := d.ReadableSecrets(ctx, id)
	keys, err := protect(readable)
	if err == nil && len(keys) > 0 {
		err = d.replaceErrs[id]
	}
	if err != nil {
		return err
	}
	for _, key := range keys {
		delete(d.readable[id], key)
	}
	d.replaced = append(d.replaced, keys...)
	return nil
}

func (d *directory) RequestFromContainer(_ context.Context, _ project.ID, url string) error {
	d.probed = append(d.probed, url)
	if d.arrive != nil {
		d.arrive(url)
	}
	return d.probeErr
}

func (d *directory) IsRegistered(_ context.Context, email string) (bool, error) {
	return d.registered[email], nil
}

func (d *directory) IsAdmin(_ context.Context, email string) (bool, error) {
	return d.admins[email], nil
}

// permissions allows everything until denied is set.
type permissions struct{ denied bool }

func (p *permissions) Require(_ context.Context, check coreaccess.Check) error {
	if p.denied || check.Permission != project.PermissionSecretsManage {
		return coreaccess.ErrDenied
	}
	return nil
}

// auditLog keeps what was recorded.
type auditLog struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

func (a *auditLog) Record(ctx context.Context, entry coreaudit.Entry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if caller, ok := coreaudit.CallerFrom(ctx); ok && entry.Actor.Empty() {
		entry.Actor = caller.Actor
	}
	a.entries = append(a.entries, entry)
}

func (a *auditLog) count(action string) int {
	total := 0
	for _, entry := range a.entries {
		if entry.Action == action {
			total++
		}
	}
	return total
}

// site records the request it gets and answers with answer.
type site struct {
	requests []service.UpstreamRequest
	started  func(context.Context)
	answer   func(service.UpstreamRequest) (service.Response, error)
}

func (s *site) Do(ctx context.Context, request service.UpstreamRequest) (service.Response, error) {
	s.requests = append(s.requests, request)
	if s.started != nil {
		s.started(ctx)
	}
	if s.answer != nil {
		return s.answer(request)
	}
	return respond(200, "ok"), nil
}

func (s *site) last(t *testing.T) service.UpstreamRequest {
	t.Helper()
	if len(s.requests) == 0 {
		t.Fatal("the site got no request")
	}
	return s.requests[len(s.requests)-1]
}

func respond(status int, body string, header ...string) service.Response {
	response := service.Response{Status: status, Header: textproto.MIMEHeader{}, Body: io.NopCloser(strings.NewReader(body))}
	for i := 0; i+1 < len(header); i += 2 {
		response.Header.Add(header[i], header[i+1])
	}
	return response
}

// fixture is a vault over real encrypted files and a fake site.
type fixture struct {
	*service.Service
	directory   *directory
	permissions *permissions
	audit       *auditLog
	site        *site
	now         time.Time
	dataDir     string
	keyPath     string
	// setupErr is why the setup script cannot be read.
	setupErr error
	baseURL  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{
		directory: &directory{
			members: map[string]bool{member: true}, admins: map[string]bool{"admin@example.com": true},
			registered: map[string]bool{member: true, "admin@example.com": true, "outsider@example.com": true},
			plain:      map[string]bool{},
			addresses:  []string{container, "fd42::7"},
			projects:   []project.Meta{{ID: projectID, Status: project.StatusRunning, Cwd: "/projects/one"}},
			readable:   map[project.ID]map[string]string{}, deleted: map[project.ID]bool{},
			refreshErrs: map[project.ID]error{}, replaceErrs: map[project.ID]error{}, lockErrs: map[project.ID]error{},
		},
		baseURL: "https://remote.test/", permissions: &permissions{}, audit: &auditLog{}, site: &site{},
		now: time.Unix(1_800_000_000, 0), dataDir: filepath.Join(dir, "data"), keyPath: filepath.Join(dir, "etc", "vault.key"),
	}
	f.Service = f.open(t)
	f.directory.arrive = func(url string) { f.arriveFrom(url, container) }
	return f
}

// arriveFrom sends a container's request for url to the gateway from ip.
func (f *fixture) arriveFrom(url, ip string) {
	rest := strings.TrimPrefix(url, "https://remote.test"+vault.GatewayRoute)
	token, key, _ := strings.Cut(rest, "/")
	_, _ = f.send(token, key, "GET", "", from(ip))
}

// open returns a service over the fixture's files, as after a restart.
func (f *fixture) open(t *testing.T) *service.Service {
	t.Helper()
	opened, err := service.Open(f.dataDir, f.keyPath, service.Dependencies{
		Projects: f.directory, Identities: f.directory, Authorizer: f.permissions, Upstream: f.site,
		ReadSetup: func(string) (string, error) { return f.directory.setup, f.setupErr },
		BaseURL:   f.baseURL, Audit: f.audit, Now: func() time.Time { return f.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	f.directory.environment = opened.Environment
	return opened
}

// secretFor is what the page saves for a secret of site.
func secretFor(site string) service.Input { return service.Input{Value: secret, BaseURL: site} }

// newSecret is one for the usual test site.
func newSecret() service.Input { return secretFor("https://api.example.com/v1") }

func (f *fixture) save(t *testing.T, key string, input service.Input) vault.Secret {
	t.Helper()
	saved, err := f.Save(context.Background(), projectID, key, input, member)
	if err != nil {
		t.Fatalf("save %s: %v", key, err)
	}
	return saved
}

// variables returns the environment of the project's container.
func (f *fixture) variables(t *testing.T) map[string]string {
	t.Helper()
	variables, err := f.Environment(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	return variables
}

// token returns the token in the project's gateway addresses.
func (f *fixture) token(t *testing.T) string {
	t.Helper()
	for _, value := range f.variables(t) {
		if strings.HasPrefix(value, "https://remote.test"+vault.GatewayRoute) {
			return tokenIn(t, value)
		}
	}
	t.Fatal("the project has no gateway address")
	return ""
}

func (f *fixture) send(token, key, method, path string, change ...func(*service.Request)) (service.Response, error) {
	request := service.Request{Method: method, Path: path, Header: textproto.MIMEHeader{}, Body: io.NopCloser(strings.NewReader("")), ClientIP: container}
	for _, apply := range change {
		apply(&request)
	}
	return f.Forward(context.Background(), token, key, request)
}

func read(t *testing.T, response service.Response) string {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func wantError(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s = %v, want %v", what, err, want)
	}
}

// randomBytes returns data that does not compress.
func randomBytes(size int) []byte {
	data := make([]byte, size)
	_, _ = rand.Read(data)
	return data
}
