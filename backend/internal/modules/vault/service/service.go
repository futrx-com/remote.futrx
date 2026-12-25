package service

import (
	"cmp"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/netip"
	"slices"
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
	moved      MovedRepository
	deps       Dependencies
	grants     *grants
	containers *containers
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
	// ReadSetup returns the setup script in a project's workspace folder, or
	// nothing when there is none. Nil means no project has one.
	ReadSetup func(folder string) (string, error)
	Audit     coreaudit.Recorder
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
	// ProjectToken returns the token of the project's lasting address. It is
	// vault.ErrUnreadable when there is no encryption key, unless create
	// makes one.
	ProjectToken(id vault.ProjectID, create bool) (string, error)
}

// MovedRepository keeps the record of the one-time move of readable secrets.
type MovedRepository interface {
	Load() (vault.MovedSecrets, error)
	Update(change func(*vault.MovedSecrets)) error
}

// Projects is what the service asks the project service.
type Projects interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	HasAccess(ctx context.Context, id project.ID, email string) (bool, error)
	// HasSecret reports whether the project has a plain secret named key,
	// which its agents can read.
	HasSecret(ctx context.Context, id project.ID, key string) (bool, error)
	// RefreshEnvironment gives the project's container and its .env file the
	// variables Service.Environment returns now, and removes the stale ones.
	RefreshEnvironment(ctx context.Context, id project.ID, stale []string) error
	// ContainerAddresses returns the network addresses of the project's
	// container.
	ContainerAddresses(ctx context.Context, id project.ID) ([]string, error)

	// The rest is for the one-time move of the secrets agents can read.

	List(ctx context.Context) ([]project.Meta, error)
	ReadableSecrets(ctx context.Context, id project.ID) ([]project.Secret, error)
	// ReplaceSecrets removes every readable copy of keys, which must be
	// protected by now, and puts their placeholders in place.
	ReplaceSecrets(ctx context.Context, id project.ID, keys []string) error
	// RequestFromContainer returns the status a request to url gets when the
	// project's running container makes it.
	RequestFromContainer(ctx context.Context, id project.ID, url string) (int, error)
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

var (
	_ Repository      = (*storage.Store)(nil)
	_ MovedRepository = (*storage.MovedStore)(nil)
)

// Open opens the protected secrets in dataDir, encrypted with the key in
// keyPath, and returns a Service over them.
func Open(dataDir, keyPath string, deps Dependencies) (*Service, error) {
	store, err := storage.New(dataDir, keyPath)
	if err != nil {
		return nil, fmt.Errorf("init vault store: %w", err)
	}
	return New(store, storage.NewMovedStore(dataDir), deps), nil
}

// New returns a Service over repo and moved.
func New(repo Repository, moved MovedRepository, deps Dependencies) *Service {
	deps.Audit = coreaudit.RecorderOrNop(deps.Audit)
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return &Service{
		repo: repo, moved: moved, deps: deps, now: deps.Now,
		grants:     &grants{now: deps.Now, active: map[string]*grant{}, calls: map[*grantedCall]struct{}{}},
		containers: &containers{lookup: deps.Projects.ContainerAddresses, now: deps.Now, known: map[vault.ProjectID]*containerAddresses{}},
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
	before := s.outsideVariables(ctx, id)
	saved, err := s.save(ctx, id, key, input, by)
	if err == nil {
		s.grants.interrupt(id, key)
		s.refresh(ctx, id, before)
		if input.Value != "" {
			s.replaced(id, key)
		}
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
	before := s.outsideVariables(ctx, id)
	err := s.repo.Delete(ctx, id, key)
	s.grants.interrupt(id, key)
	if err == nil {
		s.refresh(ctx, id, before)
		s.replaced(id, key)
	}
	s.record(ctx, coreaudit.ActionProjectProtectedSecretDelete, id, coreaudit.Meta{"key": key}, err)
	return err
}

// Protects reports whether the project's protected secrets use the variable
// key, for a placeholder or an address. The project service asks before it
// saves a plain secret of that name.
func (s *Service) Protects(ctx context.Context, id vault.ProjectID, key string) (bool, error) {
	secrets, err := s.repo.List(ctx, id)
	if err != nil {
		return false, err
	}
	for _, secret := range secrets {
		if secret.Key == key || secret.AddressVariable == key {
			return true, nil
		}
	}
	return false, nil
}

// DeleteProject removes everything kept for a deleted project.
func (s *Service) DeleteProject(ctx context.Context, id vault.ProjectID) error {
	defer s.grants.interrupt(id, "")
	s.containers.forget(id)
	s.replaced(id, "")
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
	variables := s.variables(secrets, func(vault.Secret) string { return token })
	return variables, func() { s.grants.revoke(token) }, nil
}

// GrantSetup lets the project's setup script use its protected secrets until
// the returned function is called. A secret that works outside agent runs gets
// its lasting address, because a script writes what it is given into files
// and services that must keep working.
func (s *Service) GrantSetup(ctx context.Context, id vault.ProjectID) (map[string]string, func(), error) {
	secrets, err := s.repo.List(ctx, id)
	if err != nil || len(secrets) == 0 {
		return nil, func() {}, err
	}
	token, err := s.grants.issue(id, "")
	if err != nil {
		return nil, nil, fmt.Errorf("issue vault grant: %w", err)
	}
	lasting, err := s.repo.ProjectToken(id, false)
	if err != nil {
		// The values cannot be read either, and each request will say so.
		lasting = token
	}
	variables := s.variables(secrets, func(secret vault.Secret) string {
		if secret.OutsideRuns {
			return lasting
		}
		return token
	})
	return variables, func() { s.grants.revoke(token) }, nil
}

// Environment returns the variables for everything else in the project's
// container, such as a terminal or a service: those of the secrets that work
// outside agent runs, at the project's lasting address.
func (s *Service) Environment(ctx context.Context, id vault.ProjectID) (map[string]string, error) {
	secrets, err := s.repo.List(ctx, id)
	if err != nil {
		return nil, err
	}
	secrets = slices.DeleteFunc(secrets, func(secret vault.Secret) bool { return !secret.OutsideRuns })
	if len(secrets) == 0 {
		return nil, nil
	}
	token, err := s.repo.ProjectToken(id, false)
	if errors.Is(err, vault.ErrUnreadable) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.variables(secrets, func(vault.Secret) string { return token }), nil
}

// Notice returns the moved secrets email should replace: those of the
// projects whose secrets they manage. Dismiss hides it from them for good.
func (s *Service) Notice(ctx context.Context, email string) ([]vault.ReplaceNotice, error) {
	notices := []vault.ReplaceNotice{}
	email = coreaccess.NormalizeEmail(email)
	moved, err := s.moved.Load()
	if err != nil || email == "" || slices.Contains(moved.DismissedBy, email) {
		return notices, err
	}
	for id, keys := range moved.Replace {
		err := s.checkUser(ctx, id, email)
		if err == nil {
			err = s.authorize(ctx, id)
		}
		if errors.Is(err, vault.ErrAccess) || errors.Is(err, coreaccess.ErrDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		meta, err := s.deps.Projects.Get(ctx, id)
		if errors.Is(err, project.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		notices = append(notices, vault.ReplaceNotice{ProjectID: id, Name: meta.Name, Keys: keys})
	}
	slices.SortFunc(notices, func(a, b vault.ReplaceNotice) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(string(a.ProjectID), string(b.ProjectID)))
	})
	return notices, nil
}

// Dismiss closes the notice about moved secrets for email.
func (s *Service) Dismiss(email string) error {
	email = coreaccess.NormalizeEmail(email)
	if email == "" {
		return vault.ErrAccess
	}
	return s.moved.Update(func(moved *vault.MovedSecrets) {
		if !slices.Contains(moved.DismissedBy, email) {
			moved.DismissedBy = append(moved.DismissedBy, email)
		}
	})
}

// Start moves the secrets agents can read here, once per server, and brings
// every container's variables up to date. It returns when that is done, and
// tries again while it cannot be, until ctx ends.
func (s *Service) Start(ctx context.Context) {
	// The first attempt can come before the server listens.
	for wait := vault.MoveFirstRetry; ; wait = vault.MoveRetry {
		err := s.MoveReadable(ctx)
		if err == nil {
			break
		}
		log.Printf("vault: the secrets agents can read were not all moved, trying again in %s: %v", wait, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
	// The server's address or key may have changed since the last start.
	projects, err := s.deps.Projects.List(ctx)
	if err != nil {
		log.Printf("vault: refresh containers: %v", err)
	}
	for _, meta := range projects {
		if len(s.outsideVariables(ctx, meta.ID)) == 0 {
			continue
		}
		if err := s.deps.Projects.RefreshEnvironment(ctx, meta.ID, nil); err != nil {
			log.Printf("vault: refresh the variables of project %s: %v", meta.ID, err)
		}
	}
}

// MoveReadable protects the project secrets that planMoves picks, with the
// values they have now, and removes the copies agents could read. After it
// succeeded once it does nothing. An error means that something is left to
// move; what it left out still works as before.
func (s *Service) MoveReadable(ctx context.Context) error {
	moved, err := s.moved.Load()
	if err != nil || moved.Done {
		return err
	}
	projects, err := s.deps.Projects.List(ctx)
	if err != nil {
		return err
	}
	var failed []error
	plans := map[vault.ProjectID][]move{}
	for _, meta := range projects {
		moves, err := s.plan(ctx, meta)
		if err != nil {
			failed = append(failed, fmt.Errorf("project %s: %w", meta.ID, err))
		} else if len(moves) > 0 {
			plans[meta.ID] = moves
		}
	}
	if len(plans) > 0 {
		// Behind some networks a container's requests arrive from a public
		// address and are refused. Nothing may depend on the gateway there.
		if err := s.checkReachable(ctx, projects); err != nil {
			return err
		}
	}
	for id, moves := range plans {
		if err := s.moveSecrets(ctx, id, moves); err != nil {
			failed = append(failed, fmt.Errorf("project %s: %w", id, err))
		}
	}
	if len(failed) > 0 {
		return errors.Join(failed...)
	}
	return s.moved.Update(func(moved *vault.MovedSecrets) { moved.Done = true })
}

// Forward makes one request with a protected secret for whoever token was
// given to: it checks the run or container and the rules, adds the value, and returns
// the site's answer without it.
func (s *Service) Forward(ctx context.Context, token, key string, request Request) (Response, error) {
	if id, ok := s.lastingProject(token); ok {
		s.grants.openLasting(id, token)
	}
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
	check := func() error { return s.checkUser(ctx, call.projectID, call.email) }
	if call.email == "" {
		check = func() error { return s.checkContainer(ctx, call.projectID, request.ClientIP) }
	}
	if err := check(); err != nil {
		return Response{}, err
	}
	// Without a name this only shows that the way here works.
	if call.key == "" {
		return Response{}, vault.ErrNotFound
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
		if call.email == "" {
			meta["outsideRun"] = true
		}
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
	if call.lasting && !secret.OutsideRuns {
		return Response{}, vault.ErrOnlyInRuns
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

// variables returns the environment that lets a process use secrets: their
// placeholders, their addresses with the token tokenFor picks, and settings
// for Git.
func (s *Service) variables(secrets []vault.Secret, tokenFor func(vault.Secret) string) map[string]string {
	variables := map[string]string{}
	remotes := 0
	for _, secret := range secrets {
		address := s.address(tokenFor(secret), secret.Key)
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
	return variables
}

// lastingProject returns the project whose lasting address holds token.
func (s *Service) lastingProject(token string) (vault.ProjectID, bool) {
	rest, ok := strings.CutPrefix(token, vault.ProjectTokenPrefix)
	name, _, _ := strings.Cut(rest, "-")
	id := vault.ProjectID(name)
	if !ok || !project.ValidID(id) {
		return "", false
	}
	expected, err := s.repo.ProjectToken(id, false)
	return id, err == nil && subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}

// outsideVariables returns what Environment does, or nothing when that fails.
func (s *Service) outsideVariables(ctx context.Context, id vault.ProjectID) map[string]string {
	variables, err := s.Environment(ctx, id)
	if err != nil {
		log.Printf("vault: read the variables of project %s: %v", id, err)
	}
	return variables
}

// refresh updates the project's container when a change gave it other
// variables than before. The change itself is saved already, so a failure is
// only logged; the next start of the server tries again.
func (s *Service) refresh(ctx context.Context, id vault.ProjectID, before map[string]string) {
	ctx = context.WithoutCancel(ctx)
	after := s.outsideVariables(ctx, id)
	if maps.Equal(before, after) {
		return
	}
	var stale []string
	for name := range before {
		if _, kept := after[name]; !kept {
			stale = append(stale, name)
		}
	}
	if err := s.deps.Projects.RefreshEnvironment(ctx, id, stale); err != nil {
		log.Printf("vault: refresh the variables of project %s: %v", id, err)
	}
}

// replaced takes a secret, or all of a project's when key is empty, off the
// notice about values agents could read.
func (s *Service) replaced(id vault.ProjectID, key string) {
	moved, err := s.moved.Load()
	if err == nil && len(moved.Replace[id]) > 0 {
		err = s.moved.Update(func(moved *vault.MovedSecrets) { moved.Remove(id, key) })
	}
	if err != nil {
		log.Printf("vault: update the notice about moved secrets: %v", err)
	}
}

// plan returns the secrets of one project to move.
func (s *Service) plan(ctx context.Context, meta project.Meta) ([]move, error) {
	readable, err := s.deps.Projects.ReadableSecrets(ctx, meta.ID)
	if err != nil || len(readable) == 0 {
		return nil, err
	}
	protected, err := s.repo.List(ctx, meta.ID)
	if err != nil {
		return nil, err
	}
	setup := ""
	if s.deps.ReadSetup != nil {
		if setup, err = s.deps.ReadSetup(meta.Cwd); err != nil {
			// Whether the move would break it is unknown, now and later.
			log.Printf("vault: the secrets of project %s stay readable, because its setup script cannot be read: %v", meta.ID, err)
			return nil, nil
		}
	}
	return planMoves(readable, protected, setup), nil
}

// checkReachable makes sure that a container's requests arrive here as such,
// by having a running one send a request that names no secret.
func (s *Service) checkReachable(ctx context.Context, projects []project.Meta) error {
	err := vault.ErrUnreachable
	probes := 0
	for _, meta := range projects {
		if meta.Status != project.StatusRunning || probes == vault.MoveProbes {
			continue
		}
		probes++
		token, tokenErr := s.repo.ProjectToken(meta.ID, true)
		if tokenErr != nil {
			return tokenErr
		}
		status, requestErr := s.deps.Projects.RequestFromContainer(ctx, meta.ID, s.address(token, ""))
		if requestErr != nil {
			err = fmt.Errorf("%w: %w", vault.ErrUnreachable, requestErr)
			continue
		}
		if status == vault.ProbeStatus {
			return nil
		}
		err = fmt.Errorf("%w: it answered with status %d", vault.ErrUnreachable, status)
	}
	return err
}

// moveSecrets moves the picked secrets of one project. A readable copy goes
// only after its value was read back from the vault.
func (s *Service) moveSecrets(ctx context.Context, id vault.ProjectID, moves []move) error {
	ctx = coreaudit.WithProject(ctx, string(id))
	var keys []string
	for _, next := range moves {
		next.secret.UpdatedAt = s.now().Unix()
		_, err := s.repo.Update(ctx, id, func(map[string]vault.Secret) (vault.Secret, string, error) {
			return next.secret, next.value, nil
		})
		if err == nil {
			var stored string
			if _, stored, err = s.repo.Reveal(ctx, id, next.secret.Key); err == nil && stored != next.value {
				err = vault.ErrUnreadable
			}
		}
		s.record(ctx, coreaudit.ActionProjectProtectedSecretSet, id,
			coreaudit.Meta{"key": next.secret.Key, "site": next.secret.BaseURL, "moved": true}, err)
		if err != nil {
			return err
		}
		keys = append(keys, next.secret.Key)
	}
	// Recorded first: a value agents saw must never miss from the notice.
	if err := s.moved.Update(func(moved *vault.MovedSecrets) { moved.Add(id, keys) }); err != nil {
		return err
	}
	return s.deps.Projects.ReplaceSecrets(ctx, id, keys)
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

// checkContainer requires that a request without a user comes from the
// project's own container. Its address stands in files there, so it must be of
// no use to anyone who copies it.
func (s *Service) checkContainer(ctx context.Context, id vault.ProjectID, clientIP string) error {
	owns, err := s.containers.owns(ctx, id, clientIP)
	if errors.Is(err, project.ErrNotFound) || err == nil && !owns {
		return vault.ErrInvalidGrant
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
