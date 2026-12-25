package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/storage"
)

// Service keeps protected secrets and makes the requests that use them, so
// an agent can work with a site without ever holding the login for it.
type Service struct {
	repo       Repository
	deps       Dependencies
	grants     *grants
	gatewayURL string
	now        func() time.Time
}

// Dependencies are what the service needs from the rest of the server.
type Dependencies struct {
	Projects   Projects
	Identities Identities
	// Authorizer decides who may see and change protected secrets. Without
	// one nobody may.
	Authorizer Authorizer
	// Upstream sends the requests to the sites.
	Upstream Upstream
	// BaseURL is this server's public address, where agents reach the
	// gateway.
	BaseURL string
	Audit   coreaudit.Recorder
	// Now is the clock; nil means the wall clock.
	Now func() time.Time
}

// Repository keeps protected secrets with their values encrypted.
type Repository interface {
	List(ctx context.Context, id vault.ProjectID) ([]vault.Secret, error)
	Reveal(ctx context.Context, id vault.ProjectID, key string) (vault.Secret, string, error)
	// Update runs change while the project's secrets are locked and saves
	// what it returns. An empty value keeps the stored one.
	Update(ctx context.Context, id vault.ProjectID, change func(current map[string]vault.Secret) (vault.Secret, string, error)) (vault.Secret, error)
	Delete(ctx context.Context, id vault.ProjectID, key string) error
	DeleteAll(ctx context.Context, id vault.ProjectID) error
}

// Projects is what the service asks the project service.
type Projects interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	HasAccess(ctx context.Context, id project.ID, email string) (bool, error)
	// HasSecret reports whether the project has a plain secret named key,
	// which its agents can read.
	HasSecret(ctx context.Context, id project.ID, key string) (bool, error)
}

// Identities says whether the user a run works for may still use the server.
type Identities interface {
	IsRegistered(ctx context.Context, email string) (bool, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
}

// Authorizer checks a permission of the actor on the context.
type Authorizer interface {
	Require(ctx context.Context, check coreaccess.Check) error
}

// Upstream sends one request to a site, without following redirects. It must
// refuse, with vault.ErrBlockedAddress, a site on this server or a private
// network.
type Upstream interface {
	Do(ctx context.Context, request UpstreamRequest) (Response, error)
}

var _ Repository = (*storage.Store)(nil)

// Open opens the protected secrets in dataDir, encrypted with the key in
// keyPath, and returns a Service over them.
func Open(dataDir, keyPath string, deps Dependencies) (*Service, error) {
	store, err := storage.New(dataDir, keyPath)
	if err != nil {
		return nil, fmt.Errorf("init vault store: %w", err)
	}
	return New(store, deps), nil
}

// New returns a Service over repo.
func New(repo Repository, deps Dependencies) *Service {
	deps.Audit = coreaudit.RecorderOrNop(deps.Audit)
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return &Service{
		repo: repo, deps: deps, now: deps.Now,
		grants:     &grants{now: deps.Now, active: map[string]*grant{}, calls: map[*grantedCall]struct{}{}},
		gatewayURL: strings.TrimRight(deps.BaseURL, "/") + vault.GatewayRoute,
	}
}

// List returns the project's protected secrets, without their values.
func (s *Service) List(ctx context.Context, id vault.ProjectID) ([]vault.Secret, error) {
	if err := s.authorize(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, id)
}

// Save creates or changes a protected secret and audits it. Requests in
// progress with the old settings end.
func (s *Service) Save(ctx context.Context, id vault.ProjectID, key string, input Input, by string) (vault.Secret, error) {
	if err := s.authorize(ctx, id); err != nil {
		return vault.Secret{}, err
	}
	saved, err := s.save(ctx, id, key, input, by)
	if err == nil {
		s.grants.interrupt(id, key)
	}
	s.record(ctx, coreaudit.ActionProjectProtectedSecretSet, id, coreaudit.Meta{"key": key, "site": saved.BaseURL}, err)
	return saved, err
}

// Delete removes a protected secret and audits it. Agent runs in progress
// lose it at once.
func (s *Service) Delete(ctx context.Context, id vault.ProjectID, key string) error {
	if err := s.authorize(ctx, id); err != nil {
		return err
	}
	err := s.repo.Delete(ctx, id, key)
	s.grants.interrupt(id, key)
	s.record(ctx, coreaudit.ActionProjectProtectedSecretDelete, id, coreaudit.Meta{"key": key}, err)
	return err
}

// Protects reports whether the project protects a secret named key. The
// project service asks before it saves a plain secret of that name.
func (s *Service) Protects(ctx context.Context, id vault.ProjectID, key string) (bool, error) {
	secrets, err := s.repo.List(ctx, id)
	if err != nil {
		return false, err
	}
	for _, secret := range secrets {
		if secret.Key == key {
			return true, nil
		}
	}
	return false, nil
}

// DeleteProject removes everything kept for a deleted project.
func (s *Service) DeleteProject(ctx context.Context, id vault.ProjectID) error {
	defer s.grants.interrupt(id, "")
	return s.repo.DeleteAll(ctx, id)
}

// GrantRun lets one agent run of the project use its protected secrets on
// behalf of email. It returns the variables for the agent's environment,
// which hold placeholders and gateway addresses, and the function that ends
// the access. A project without protected secrets needs neither.
func (s *Service) GrantRun(ctx context.Context, id vault.ProjectID, email string) (map[string]string, func(), error) {
	email = coreaccess.NormalizeEmail(email)
	if id == "" || email == "" {
		return nil, nil, nil
	}
	secrets, err := s.repo.List(ctx, id)
	if err != nil || len(secrets) == 0 {
		return nil, nil, err
	}
	token, err := s.grants.issue(id, email)
	if err != nil {
		return nil, nil, fmt.Errorf("issue vault grant: %w", err)
	}
	variables := map[string]string{}
	remotes := 0
	for _, secret := range secrets {
		address := s.address(token, secret.Key)
		variables[secret.Key] = secret.Placeholder()
		variables[secret.AddressVariable] = address
		// Git reads configuration from numbered variables. These make it use
		// the gateway for the remotes a repository already has.
		for _, remote := range secret.GitRemotes() {
			number := strconv.Itoa(remotes)
			variables["GIT_CONFIG_KEY_"+number] = "url." + address + "/.insteadOf"
			variables["GIT_CONFIG_VALUE_"+number] = remote
			remotes++
		}
	}
	if remotes > 0 {
		variables["GIT_CONFIG_COUNT"] = strconv.Itoa(remotes)
	}
	return variables, func() { s.grants.revoke(token) }, nil
}

// Forward makes one request with a protected secret for the run that token
// was given to: it checks the run and the rules, adds the value, and returns
// the site's answer without it.
func (s *Service) Forward(ctx context.Context, token, key string, request Request) (Response, error) {
	ctx, call := s.grants.begin(ctx, token, key)
	if call == nil {
		return Response{}, vault.ErrInvalidGrant
	}
	// The connection to the site closes only after the agent's body has been
	// read, which an agent could put off forever.
	keep := func() bool { return true }
	if request.Interrupt != nil {
		keep = context.AfterFunc(ctx, request.Interrupt)
	}
	end := func() {
		keep()
		s.grants.end(call)
	}
	response, err := s.forwardFor(ctx, call, request)
	if err != nil {
		end()
		return Response{}, err
	}
	response.Body = &grantedBody{ReadCloser: response.Body, end: end}
	return response, nil
}

// forwardFor checks who a call is for, sends it and audits it.
func (s *Service) forwardFor(ctx context.Context, call *grantedCall, request Request) (Response, error) {
	if !fromThisServer(request.ClientIP) {
		return Response{}, vault.ErrInvalidGrant
	}
	ctx = coreaudit.WithProject(coreaudit.WithCaller(ctx, coreaudit.Caller{
		Actor: coreaudit.Actor{Email: call.email}, IP: request.ClientIP,
	}), string(call.projectID))
	if err := s.checkUser(ctx, call.projectID, call.email); err != nil {
		return Response{}, err
	}
	response, err := s.send(ctx, call, request)
	// Any other error means the site never got the request.
	refused := err != nil && !errors.Is(err, vault.ErrUpstream) && !errors.Is(err, vault.ErrUncheckable)
	// Reads are recorded once per run and secret; a clone or a listing would
	// otherwise fill the log. Everything that may change something always is,
	// also when no answer came back.
	record, action := true, coreaudit.ActionProjectProtectedSecretUse
	switch {
	case refused:
		record, action = s.grants.countRefusal(call.token), coreaudit.ActionProjectProtectedSecretRefuse
	case request.reads():
		record = err == nil && s.grants.firstRead(call.token, call.key)
	}
	if record {
		meta := coreaudit.Meta{"key": call.key, "method": request.Method, "path": request.Path}
		if names := parameterNames(request.RawQuery); names != "" {
			meta["parameters"] = names
		}
		if err == nil {
			meta["status"] = response.Status
		}
		s.record(ctx, action, call.projectID, meta, err)
	}
	return response, err
}

// save checks input and stores it.
func (s *Service) save(ctx context.Context, id vault.ProjectID, key string, input Input, by string) (vault.Secret, error) {
	next, err := input.secret(key)
	if err != nil {
		return vault.Secret{}, err
	}
	if _, err := s.deps.Projects.Get(ctx, id); err != nil {
		return vault.Secret{}, err
	}
	for _, name := range []string{next.Key, next.AddressVariable} {
		plain, err := s.deps.Projects.HasSecret(ctx, id, name)
		if err != nil {
			return vault.Secret{}, err
		}
		if plain {
			return vault.Secret{}, fmt.Errorf("%s: %w", name, vault.ErrPlainSecret)
		}
	}
	next.UpdatedAt, next.UpdatedBy = s.now().Unix(), by
	return s.repo.Update(ctx, id, func(current map[string]vault.Secret) (vault.Secret, string, error) {
		stored, exists := current[key]
		if !exists && len(current) >= vault.MaxPerProject {
			return vault.Secret{}, "", vault.ErrTooManySecrets
		}
		if input.Value == "" && (!exists || !stored.SameDestination(next)) {
			return vault.Secret{}, "", vault.ErrValueRequired
		}
		for _, other := range current {
			if other.Key != key && (other.Key == next.AddressVariable || other.AddressVariable == next.AddressVariable || other.AddressVariable == key) {
				return vault.Secret{}, "", vault.ErrVariableTaken
			}
		}
		return next, input.Value, nil
	})
}

// send checks request against the rules of the secret and sends it.
func (s *Service) send(ctx context.Context, call *grantedCall, request Request) (Response, error) {
	secret, value, err := s.repo.Reveal(ctx, call.projectID, call.key)
	if err != nil {
		return Response{}, err
	}
	// TRACE answers with the request it received, login included.
	if request.Method == "TRACE" || request.Method == "CONNECT" || strings.Trim(request.Method, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" ||
		request.Header.Get("Upgrade") != "" {
		return Response{}, vault.ErrMethod
	}
	if err := allowed(secret, request); err != nil {
		return Response{}, err
	}
	outgoing, err := newUpstreamRequest(secret, request)
	if err != nil {
		return Response{}, err
	}
	if !request.reads() && !s.grants.countChange(call.token) {
		return Response{}, vault.ErrTooManyChanges
	}
	requested := *outgoing.URL
	outgoing.authenticate(secret, value)
	redactor := newRedactor(secret, value)
	response, err := s.deps.Upstream.Do(ctx, outgoing)
	if errors.Is(err, vault.ErrBlockedAddress) {
		return Response{}, vault.ErrBlockedAddress
	}
	if err != nil {
		return Response{}, fmt.Errorf("%w: %s", vault.ErrUpstream, redactor.text(err.Error()))
	}
	answer, err := response.forAgent(redactor, secret, &requested, s.address(call.token, call.key))
	if err != nil {
		_ = response.Body.Close()
	}
	return answer, err
}

// address returns where a run sends the requests that use key.
func (s *Service) address(token, key string) string {
	return s.gatewayURL + token + "/" + key
}

// authorize requires the permission to manage the project's secrets.
func (s *Service) authorize(ctx context.Context, id vault.ProjectID) error {
	if !project.ValidID(id) {
		return project.ErrInvalidID
	}
	if s.deps.Authorizer == nil {
		return coreaccess.ErrDenied
	}
	return s.deps.Authorizer.Require(ctx, coreaccess.Check{
		Permission: project.PermissionSecretsManage,
		Scope:      coreaccess.ProjectScope(string(id)),
	})
}

// checkUser requires that the user a run works for is still registered and
// still belongs to the project, or is an administrator.
func (s *Service) checkUser(ctx context.Context, id vault.ProjectID, email string) error {
	registered, err := s.deps.Identities.IsRegistered(ctx, email)
	if err != nil {
		return err
	}
	if !registered {
		return vault.ErrAccess
	}
	if admin, err := s.deps.Identities.IsAdmin(ctx, email); err != nil || admin {
		return err
	}
	member, err := s.deps.Projects.HasAccess(ctx, id, email)
	if err == nil && !member {
		return vault.ErrAccess
	}
	return err
}

// record writes one audit entry about a project's protected secrets.
func (s *Service) record(ctx context.Context, action string, id vault.ProjectID, meta coreaudit.Meta, err error) {
	entry := coreaudit.Entry{
		Action: action, ProjectID: string(id), Meta: meta, OK: err == nil,
		Target: coreaudit.Target{Type: coreaudit.TargetSecret},
	}
	// The log page shows the target, so it names the secret and the request.
	entry.Target.ID, _ = meta["key"].(string)
	if method, ok := meta["method"].(string); ok {
		entry.Target.Name = fmt.Sprintf("%s · %s %v", entry.Target.ID, method, meta["path"])
	}
	if err != nil {
		entry.Error = err.Error()
	}
	s.deps.Audit.Record(ctx, entry)
}

// allowed checks request against the secret's rules. The refusal lists them,
// so an agent can see what it may do instead of guessing.
func allowed(secret vault.Secret, request Request) error {
	path, err := vault.ParseRequestPath(request.Path)
	if err != nil {
		return err
	}
	for _, text := range secret.Rules {
		if rule, err := vault.ParseRule(text); err == nil && rule.Allows(request.Method, path, request.RawQuery) {
			return nil
		}
	}
	rules := append([]string(nil), secret.Rules...)
	sort.Strings(rules)
	return fmt.Errorf("%w. Allowed: %s", vault.ErrNotAllowed, strings.Join(rules, ", "))
}

// parameterNames lists the names in a query, for the audit log. Values may be
// private, but a name can change what a request does.
func parameterNames(rawQuery string) string {
	var names []string
	for _, pair := range strings.Split(rawQuery, "&") {
		if name, _, _ := strings.Cut(pair, "="); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// fromThisServer reports whether a request came from a container or the
// server itself. A gateway address copied elsewhere is useless there.
func fromThisServer(clientIP string) bool {
	ip, err := netip.ParseAddr(clientIP)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}
