package service

import (
	"cmp"
	"context"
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
	state      StateRepository
	deps       Dependencies
	grants     *grants
	signer     signer
	containers *containers
	mover      *mover
	server     vault.Server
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

// containerUpdate is what has to follow a change of a project's secrets: its
// container and .env file get new variables, without the stale ones.
type containerUpdate struct {
	projectID vault.ProjectID
	stale     []string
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
	// Sign returns a signature of text that only this server can make. It is
	// vault.ErrUnreadable when there is no encryption key, unless create
	// makes one.
	Sign(text string, create bool) (string, error)
}

// StateRepository keeps what the service remembers about itself.
type StateRepository interface {
	Load() (vault.State, error)
	Update(change func(*vault.State)) error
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
	// MoveSecrets passes the project's plain secrets to protect and replaces
	// every readable copy of the keys it returns by their placeholders. No
	// secret of the project changes meanwhile.
	MoveSecrets(ctx context.Context, id project.ID, protect func(readable []project.Secret) ([]string, error)) error
	// RequestFromContainer has the project's running container send a request
	// to url.
	RequestFromContainer(ctx context.Context, id project.ID, url string) error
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
	_ StateRepository = (*storage.StateStore)(nil)
)

// Open opens the protected secrets in dataDir, encrypted with the key in
// keyPath, and returns a Service over them.
func Open(dataDir, keyPath string, deps Dependencies) (*Service, error) {
	return open(dataDir, vault.Server{GatewayURL: strings.TrimRight(deps.BaseURL, "/") + vault.GatewayRoute, KeyFile: keyPath}, deps)
}

// OpenBeside is Open for another process of the same server, such as the one
// that replaces containers during an update. It hands out addresses of the
// server's gateway, so it uses the settings the server last started with.
func OpenBeside(dataDir string, deps Dependencies) (*Service, error) {
	state, err := storage.NewStateStore(dataDir).Load()
	if err != nil {
		return nil, err
	}
	return open(dataDir, state.Server, deps)
}

// open returns a Service over the files in dataDir for server.
func open(dataDir string, server vault.Server, deps Dependencies) (*Service, error) {
	repo, err := storage.New(dataDir, server.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("init vault store: %w", err)
	}
	return New(repo, storage.NewStateStore(dataDir), server, deps), nil
}

// New returns a Service over repo and state that hands out addresses of
// server's gateway.
func New(repo Repository, state StateRepository, server vault.Server, deps Dependencies) *Service {
	deps.Audit = coreaudit.RecorderOrNop(deps.Audit)
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.ReadSetup == nil {
		deps.ReadSetup = func(string) (string, error) { return "", nil }
	}
	s := &Service{
		repo: repo, state: state, deps: deps, now: deps.Now, server: server,
		grants:     &grants{now: deps.Now, active: map[string]*grant{}, calls: map[*grantedCall]struct{}{}},
		signer:     signer{sign: repo.Sign, now: deps.Now},
		containers: &containers{lookup: deps.Projects.ContainerAddresses, now: deps.Now, known: map[vault.ProjectID]*containerAddresses{}, reached: map[vault.ProjectID]bool{}},
	}
	s.mover = &mover{
		repo: s.repo, state: s.state, projects: deps.Projects, readSetup: deps.ReadSetup,
		signer: s.signer, containers: s.containers, address: s.address, record: s.record, now: s.now,
	}
	return s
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
	var update *containerUpdate
	saved, err := s.save(ctx, id, key, input, by, func(current map[string]vault.Secret, next vault.Secret) {
		update = s.announce(id, current, next.OutsideRuns || current[key].OutsideRuns)
	})
	s.finish(ctx, update)
	if err == nil {
		s.grants.interrupt(id, key)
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
	secrets, err := s.repo.List(ctx, id)
	if err == nil {
		current := byKey(secrets)
		update := s.announce(id, current, current[key].OutsideRuns)
		err = s.repo.Delete(ctx, id, key)
		s.finish(ctx, update)
	}
	s.grants.interrupt(id, key)
	if err == nil {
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
	return errors.Join(
		s.repo.DeleteAll(ctx, id),
		s.state.Update(func(state *vault.State) { state.Forget(id) }),
	)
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
	token, err := s.signer.setup(id)
	if errors.Is(err, vault.ErrUnreadable) {
		// The values cannot be read either, and each request will say so.
		token, err = s.grants.issue(id, "")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("issue vault grant: %w", err)
	}
	lasting, err := s.signer.lasting(id)
	if err != nil {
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
// outside agent runs, at the project's lasting address. After an error, which
// a missing encryption key is too, the container is brought up to date later.
func (s *Service) Environment(ctx context.Context, id vault.ProjectID) (map[string]string, error) {
	secrets, err := s.repo.List(ctx, id)
	if err == nil {
		secrets = outsideRuns(secrets)
		if len(secrets) == 0 {
			return nil, nil
		}
		var token string
		if token, err = s.signer.lasting(id); err == nil {
			return s.variables(secrets, func(vault.Secret) string { return token }), nil
		}
	}
	s.Postpone(id)
	return nil, err
}

// Postpone has the project's container brought up to date later.
func (s *Service) Postpone(id vault.ProjectID) {
	s.postpone(id, nil)
}

// Notice returns the moved secrets email should replace: those of the
// projects whose secrets they manage. Dismiss hides it from them for good.
func (s *Service) Notice(ctx context.Context, email string) ([]vault.ReplaceNotice, error) {
	notices := []vault.ReplaceNotice{}
	email = coreaccess.NormalizeEmail(email)
	state, err := s.state.Load()
	if err != nil || email == "" || slices.Contains(state.DismissedBy, email) {
		return notices, err
	}
	for id, keys := range state.Replace {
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
	return s.state.Update(func(state *vault.State) {
		if !slices.Contains(state.DismissedBy, email) {
			state.DismissedBy = append(state.DismissedBy, email)
		}
	})
}

// Start keeps the containers' variables up to date and moves the secrets
// agents can read here, once per server. What cannot be done now is tried
// again until ctx ends.
func (s *Service) Start(ctx context.Context) {
	update := func() {
		if err := s.UpdateContainers(ctx); err != nil {
			log.Printf("vault: bring the variables of containers up to date: %v", err)
		}
	}
	update()
	for wait := vault.MoveDelay; ; wait = vault.RetryInterval {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		update()
		if err := s.MoveReadable(ctx); err != nil {
			log.Printf("vault: not every secret agents can read was moved yet: %v", err)
		}
	}
}

// UpdateContainers records where this server's gateway is and gives new
// variables to the containers that need them: all that have any when an
// address from before no longer works, and those an earlier change did not
// reach.
func (s *Service) UpdateContainers(ctx context.Context) error {
	server := s.server
	keyID, err := s.signer.keyID(false)
	if err != nil && !errors.Is(err, vault.ErrUnreadable) {
		return err
	}
	server.KeyID = keyID
	state, err := s.state.Load()
	if err != nil {
		return err
	}
	before := state.Server
	outdated := state.SetServer(server)
	if outdated {
		projects, err := s.deps.Projects.List(ctx)
		if err != nil {
			return err
		}
		for _, meta := range projects {
			secrets, err := s.repo.List(ctx, meta.ID)
			if err != nil || len(outsideRuns(secrets)) > 0 {
				s.Postpone(meta.ID)
			}
		}
	}
	if state.Server != before {
		if err := s.state.Update(func(state *vault.State) { state.SetServer(server) }); err != nil {
			return err
		}
	}
	if state, err = s.state.Load(); err != nil {
		return err
	}
	for id := range state.Refresh {
		s.updateContainer(ctx, id)
	}
	return nil
}

// MoveReadable protects the project secrets that planMoves picks, with the
// values they have now, and removes the copies agents could read. After it
// succeeded once it does nothing. An error means that something is left to
// move; what it left out still works as before.
func (s *Service) MoveReadable(ctx context.Context) error {
	return s.mover.run(ctx)
}

// Forward makes one request with a protected secret for whoever token was
// given to: it checks the run or container and the rules, adds the value, and
// returns the site's answer without it.
func (s *Service) Forward(ctx context.Context, token, key string, request Request) (Response, error) {
	if signed, ok := s.signer.check(token); ok {
		s.grants.open(token, signed)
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

// save checks input and stores it, after calling before with what it changes.
func (s *Service) save(
	ctx context.Context, id vault.ProjectID, key string, input Input, by string,
	before func(current map[string]vault.Secret, next vault.Secret),
) (vault.Secret, error) {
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
			if other.Key != key && other.SharesVariable(next) {
				return vault.Secret{}, "", vault.ErrVariableTaken
			}
		}
		before(current, next)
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

// announce records, before a secret changes, that the project's container has
// to follow, so that it does even when the server stops in between. It returns
// the update to finish afterwards, or nil when nothing there changes.
func (s *Service) announce(id vault.ProjectID, current map[string]vault.Secret, changes bool) *containerUpdate {
	if !changes {
		return nil
	}
	variables := s.variables(outsideRuns(slices.Collect(maps.Values(current))), func(vault.Secret) string { return "" })
	update := &containerUpdate{projectID: id, stale: slices.Collect(maps.Keys(variables))}
	s.postpone(id, update.stale)
	return update
}

// finish makes the update that announce returned.
func (s *Service) finish(ctx context.Context, update *containerUpdate) {
	if update != nil {
		s.updateContainer(context.WithoutCancel(ctx), update.projectID, update.stale...)
	}
}

// updateContainer gives the project's container and .env file their current
// variables, without those of the stale ones that are not. The change they
// come from is saved already, so a failure is only logged; it is tried again
// later.
func (s *Service) updateContainer(ctx context.Context, id vault.ProjectID, stale ...string) {
	state, err := s.state.Load()
	if err != nil {
		log.Printf("vault: read what is left to update: %v", err)
	}
	stale = append(stale, state.Refresh[id]...)
	slices.Sort(stale)
	stale = slices.Compact(stale)
	if err := s.deps.Projects.RefreshEnvironment(ctx, id, stale); err != nil && !errors.Is(err, project.ErrNotFound) {
		log.Printf("vault: update the variables of project %s, trying again later: %v", id, err)
		s.postpone(id, stale)
		return
	}
	if err := s.state.Update(func(state *vault.State) { delete(state.Refresh, id) }); err != nil {
		log.Printf("vault: record that project %s is up to date: %v", id, err)
	}
}

// postpone records that a project's variables, and removing the stale ones,
// are left to do.
func (s *Service) postpone(id vault.ProjectID, stale []string) {
	state, err := s.state.Load()
	if _, waiting := state.Refresh[id]; err == nil && waiting && len(stale) == 0 {
		return
	}
	if err == nil {
		err = s.state.Update(func(state *vault.State) { state.Postpone(id, stale) })
	}
	if err != nil {
		log.Printf("vault: record that project %s is not up to date: %v", id, err)
	}
}

// replaced takes a secret off the notice about values agents could read.
func (s *Service) replaced(id vault.ProjectID, key string) {
	state, err := s.state.Load()
	if err == nil && len(state.Replace[id]) > 0 {
		err = s.state.Update(func(state *vault.State) { state.Replaced(id, key) })
	}
	if err != nil {
		log.Printf("vault: update the notice about moved secrets: %v", err)
	}
}

// address returns where a run sends the requests that use key.
func (s *Service) address(token, key string) string {
	return s.server.GatewayURL + token + "/" + key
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
	if err == nil {
		s.containers.arrived(id)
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

// outsideRuns returns those of secrets that also work outside agent runs.
func outsideRuns(secrets []vault.Secret) []vault.Secret {
	return slices.DeleteFunc(slices.Clone(secrets), func(secret vault.Secret) bool { return !secret.OutsideRuns })
}

// byKey returns secrets by their keys.
func byKey(secrets []vault.Secret) map[string]vault.Secret {
	keyed := make(map[string]vault.Secret, len(secrets))
	for _, secret := range secrets {
		keyed[secret.Key] = secret
	}
	return keyed
}
