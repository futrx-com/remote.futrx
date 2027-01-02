package service

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/storage"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Service keeps protected secrets and makes the requests that use them, so
// an agent can work with a site without ever holding the login for it.
type Service struct {
	repo       Repository
	state      StateRepository
	deps       Dependencies
	calls      *calls
	signer     signer
	containers *containers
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
	Streams  StreamProvider
	Mail     MailProvider
	// BaseURL is this server's public address, where agents reach the
	// gateway.
	BaseURL string
	Audit   coreaudit.Recorder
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
	// Delete calls before with the project's current secrets, while they are
	// locked, when there is one to delete.
	Delete(ctx context.Context, id vault.ProjectID, key string, before func(current map[string]vault.Secret)) error
	DeleteAll(ctx context.Context, id vault.ProjectID) error
	// Sign returns a signature of text that only this server can make. It is
	// vault.ErrUnreadable when there is no encryption key.
	Sign(text string) (string, error)
}

// StateRepository keeps what the service remembers about itself.
type StateRepository interface {
	Load() (vault.State, error)
	Update(change func(*vault.State)) error
}

// Projects is what the service asks the project service.
type Projects interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	ListVisible(ctx context.Context, email string, admin bool) ([]project.Meta, error)
	// HasSecret reports whether the project has a plain secret named key,
	// which its agents can read.
	HasSecret(ctx context.Context, id project.ID, key string) (bool, error)
	// RefreshEnvironment gives the project's container and its .env file the
	// variables Service.Environment returns now, and removes the stale ones.
	RefreshEnvironment(ctx context.Context, id project.ID, stale []string) error
	// ContainerAddresses returns the network addresses of the project's
	// container.
	ContainerAddresses(ctx context.Context, id project.ID) ([]string, error)
	List(ctx context.Context) ([]project.Meta, error)
	HasVariablesBefore(ctx context.Context, id project.ID, before int64) (bool, error)
}

// Identities says whether a user may still use the server.
type Identities interface {
	IsRegistered(ctx context.Context, email string) (bool, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
}

// Authorizer checks a permission of the actor on the context.
type Authorizer interface {
	Require(ctx context.Context, check coreaccess.Check) error
}

// StreamProvider terminates SSH or database authentication on the host.
type StreamProvider interface {
	Serve(context.Context, net.Conn, vault.Secret, string) error
}

// MailProvider performs bounded mailbox operations against one saved login.
type MailProvider interface {
	Do(context.Context, vault.Secret, string, api.MailRequest) (api.MailResult, error)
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
	s := &Service{
		repo: repo, state: state, deps: deps, now: deps.Now, server: server,
		calls:      &calls{now: deps.Now, active: map[*call]struct{}{}, days: map[vault.ProjectID]*day{}},
		signer:     signer{sign: repo.Sign},
		containers: &containers{lookup: deps.Projects.ContainerAddresses, now: deps.Now, known: map[vault.ProjectID]*containerAddresses{}},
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
	saved, err := s.save(ctx, id, key, input, by, func(current map[string]vault.Secret) {
		update = s.announce(id, current)
	})
	if err == nil {
		s.calls.interrupt(id, key)
	}
	s.finish(ctx, update)
	s.record(ctx, coreaudit.ActionProjectProtectedSecretSet, id, coreaudit.Meta{"key": key, "site": saved.BaseURL}, err)
	return saved, err
}

// Delete removes a protected secret and audits it. It stops working at once.
func (s *Service) Delete(ctx context.Context, id vault.ProjectID, key string) error {
	if err := s.authorize(ctx, id); err != nil {
		return err
	}
	var update *containerUpdate
	err := s.repo.Delete(ctx, id, key, func(current map[string]vault.Secret) {
		update = s.announce(id, current)
	})
	s.calls.interrupt(id, key)
	s.finish(ctx, update)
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
	defer s.calls.forget(id)
	s.containers.forget(id)
	return errors.Join(
		s.repo.DeleteAll(ctx, id),
		s.state.Update(func(state *vault.State) { state.Forget(id) }),
	)
}

// Environment returns the variables that let everything in the project's
// container use its protected secrets, such as an agent, a terminal, a service
// or the setup script. They hold placeholders and gateway addresses, which
// stay the same as long as the secrets do. After an error, which a missing
// encryption key is too, the container is brought up to date later.
func (s *Service) Environment(ctx context.Context, id vault.ProjectID) (map[string]string, error) {
	secrets, err := s.repo.List(ctx, id)
	if err == nil && len(secrets) == 0 {
		return nil, nil
	}
	var token string
	if err == nil {
		token, err = s.signer.token(id)
	}
	if err != nil {
		s.Postpone(id)
		return nil, err
	}
	return s.variables(secrets, token), nil
}

// Guide tells the project's agents which site each secret is for, and where to
// send the requests that use it. It is empty when there are no secrets.
func (s *Service) Guide(ctx context.Context, id vault.ProjectID) (string, error) {
	secrets, err := s.repo.List(ctx, id)
	if err != nil || len(secrets) == 0 {
		return "", err
	}
	var sites, logins []string
	names, addresses := map[string][]string{}, map[string]string{}
	for _, secret := range secrets {
		if secret.Mail() {
			continue
		}
		if secret.Stream() {
			destination := secret.Host
			if secret.Database != "" {
				destination += "/" + secret.Database
			}
			logins = append(logins, fmt.Sprintf("\n- %s login for %s as %s via $%s. See the Secrets guide for the local bridge.", secret.Protocol, destination, secret.Username, secret.AddressVariable))
			continue
		}
		if names[secret.BaseURL] == nil {
			sites = append(sites, secret.BaseURL)
			addresses[secret.BaseURL] = secret.AddressVariable
		}
		names[secret.BaseURL] = append(names[secret.BaseURL], "`$"+secret.Key+"`")
	}
	if len(sites)+len(logins) == 0 {
		return "", nil
	}
	var guide strings.Builder
	guide.WriteString("Secrets of this project:\n")
	for _, site := range sites {
		fmt.Fprintf(&guide, "\n- %s for `%s`: send requests to `$%s`", strings.Join(names[site], ", "), site, addresses[site])
	}
	guide.WriteString(strings.Join(logins, ""))
	return guide.String(), nil
}

// Postpone has the project's container brought up to date later.
func (s *Service) Postpone(id vault.ProjectID) {
	s.postpone(id, nil)
}

// Notice lists projects with pre-vault variables the user can manage.
// Only check for variables after verifying access to the project.
func (s *Service) Notice(ctx context.Context, email string) ([]vault.ReviewProject, error) {
	notices := []vault.ReviewProject{}
	email = coreaccess.NormalizeEmail(email)
	state, err := s.state.Load()
	if err != nil || email == "" || state.VariablesBefore == 0 || slices.Contains(state.DismissedBy, email) {
		return notices, err
	}
	registered, err := s.deps.Identities.IsRegistered(ctx, email)
	if err != nil || !registered {
		return notices, err
	}
	admin, err := s.deps.Identities.IsAdmin(ctx, email)
	if err != nil {
		return nil, err
	}
	projects, err := s.deps.Projects.ListVisible(ctx, email, admin)
	if err != nil {
		return nil, err
	}
	for _, meta := range projects {
		if time.UnixMilli(meta.CreatedAt).Unix() >= state.VariablesBefore {
			continue
		}
		err := s.authorize(ctx, meta.ID)
		if errors.Is(err, coreaccess.ErrDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		found, err := s.deps.Projects.HasVariablesBefore(ctx, meta.ID, state.VariablesBefore)
		if errors.Is(err, project.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if found {
			notices = append(notices, vault.ReviewProject{ProjectID: meta.ID, Name: meta.Name})
		}
	}
	slices.SortFunc(notices, func(a, b vault.ReviewProject) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(string(a.ProjectID), string(b.ProjectID)))
	})
	return notices, nil
}

// Dismiss closes the variable review notice for this user.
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

// Start keeps the containers' variables up to date.
func (s *Service) Start(ctx context.Context) {
	ticker := time.NewTicker(vault.RetryInterval)
	defer ticker.Stop()
	for {
		if err := s.UpdateContainers(ctx); err != nil {
			log.Printf("vault: bring the variables of containers up to date: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// UpdateContainers records where this server's gateway is and gives new
// variables to the containers that need them: all that have any when an
// address from before no longer works, and those an earlier change did not
// reach.
func (s *Service) UpdateContainers(ctx context.Context) error {
	server := s.server
	keyID, err := s.signer.keyID()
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
			if err != nil || len(secrets) > 0 {
				s.Postpone(meta.ID)
			}
		}
	}
	if state.Server != before || state.VariablesBefore == 0 {
		if err := s.state.Update(func(state *vault.State) {
			state.SetServer(server)
			if state.VariablesBefore == 0 {
				state.VariablesBefore = s.now().Unix()
			}
		}); err != nil {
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

// Forward makes one request with a protected secret for the project that token
// belongs to: it checks that its container asks, adds the value, and those of
// the project's other secrets for that site where the request has their
// placeholders, and returns the site's answer without them.
func (s *Service) Forward(ctx context.Context, token, key string, request Request) (Response, error) {
	if !fromThisServer(request.ClientIP) {
		return Response{}, vault.ErrInvalidAddress
	}
	id, err := s.signer.project(token)
	if err != nil {
		return Response{}, err
	}
	ctx, call := s.calls.begin(ctx, token, id, key)
	// The connection to the site closes only after the caller's body has been
	// read, which an agent could put off forever.
	keep := func() bool { return true }
	if request.Interrupt != nil {
		keep = context.AfterFunc(ctx, request.Interrupt)
	}
	end := func() {
		keep()
		s.calls.end(call)
	}
	response, err := s.send(ctx, call, request)
	if err != nil {
		end()
		return Response{}, err
	}
	response.Body = &callBody{ReadCloser: response.Body, end: end}
	return response, nil
}

// save checks input and stores it, after calling before with what it changes.
func (s *Service) save(
	ctx context.Context, id vault.ProjectID, key string, input Input, by string,
	before func(current map[string]vault.Secret),
) (vault.Secret, error) {
	next, err := input.secret(key)
	if err != nil {
		return vault.Secret{}, err
	}
	if _, err := s.deps.Projects.Get(ctx, id); err != nil {
		return vault.Secret{}, err
	}
	plain, err := s.deps.Projects.HasSecret(ctx, id, key)
	if err != nil {
		return vault.Secret{}, err
	}
	if plain {
		return vault.Secret{}, fmt.Errorf("%s: %w", key, vault.ErrPlainSecret)
	}
	var variables []string
	for _, name := range addressVariables(next) {
		plain, err := s.deps.Projects.HasSecret(ctx, id, name)
		if err != nil {
			return vault.Secret{}, err
		}
		if !plain {
			variables = append(variables, name)
		}
	}
	next.UpdatedAt, next.UpdatedBy = s.now().Unix(), by
	if next.Mail() && by == "" {
		return vault.Secret{}, vault.ErrAccess
	}
	return s.repo.Update(ctx, id, func(current map[string]vault.Secret) (vault.Secret, string, error) {
		stored, exists := current[key]
		if !exists && len(current) >= vault.MaxPerProject {
			return vault.Secret{}, "", vault.ErrTooManySecrets
		}
		if input.Value == "" && (!exists || !stored.SameDestination(next)) {
			return vault.Secret{}, "", vault.ErrValueRequired
		}
		if next.Protocol != "" {
			next.Revision = stored.Revision
			if input.Value != "" {
				next.Revision = rand.Text()
			}
		}
		if exists && stored.SameDestination(next) {
			// What already uses the secret keeps finding its address.
			variables = []string{stored.AddressVariable}
		}
		if next.AddressVariable = freeVariable(next, variables, current); next.AddressVariable == "" {
			return vault.Secret{}, "", vault.ErrVariableTaken
		}
		before(current)
		return next, input.Value, nil
	})
}

// send checks the caller, adds the values and sends the request to the site.
func (s *Service) send(ctx context.Context, call *call, request Request) (Response, error) {
	if err := s.checkContainer(ctx, call.projectID, request.ClientIP); err != nil {
		return Response{}, err
	}
	return s.forwardHTTP(ctx, call, request)
}

// forwardHTTP authenticates and filters one request after the caller has been
// verified through the project gateway or the installed application's grant.
func (s *Service) forwardHTTP(ctx context.Context, call *call, request Request) (Response, error) {
	if call.key == "" {
		return Response{}, vault.ErrNotFound
	}
	secrets, fill, err := reveal(ctx, s.repo, call, request.Path)
	if err != nil {
		return Response{}, err
	}
	secret := secrets[0]
	// TRACE answers with the request it received, login included.
	if request.Method == "TRACE" || request.Method == "CONNECT" || strings.Trim(request.Method, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" ||
		request.Header.Get("Upgrade") != "" {
		return Response{}, vault.ErrMethod
	}
	outgoing, err := newUpstreamRequest(secret.Secret, fill, request)
	if err != nil {
		return Response{}, err
	}
	requested := *outgoing.URL
	if err := outgoing.authenticate(fill, secret.value); err != nil {
		return Response{}, err
	}
	if !request.reads() && !s.calls.countChange(call.projectID) {
		return Response{}, vault.ErrTooManyChanges
	}
	redactor := newRedactor(secrets)
	response, err := s.deps.Upstream.Do(ctx, outgoing)
	if errors.Is(err, vault.ErrBlockedAddress) {
		return Response{}, vault.ErrBlockedAddress
	}
	if errors.Is(err, vault.ErrLatePlaceholder) {
		return Response{}, vault.ErrLatePlaceholder
	}
	if refused := fill.used.refusal(); err != nil && refused != nil {
		return Response{}, refused
	}
	if err != nil {
		return Response{}, fmt.Errorf("%w: %s", vault.ErrUpstream, redactor.text(err.Error()))
	}
	address := ""
	if call.token != "" {
		address = s.address(call.token, call.key)
	}
	answer, err := response.forAgent(redactor, secret.Secret, &requested, address)
	if err != nil {
		_ = response.Body.Close()
	}
	return answer, err
}

// variables gives each secret a placeholder and a gateway address.
func (s *Service) variables(secrets []vault.Secret, token string) map[string]string {
	variables := make(map[string]string, 2*len(secrets))
	for _, secret := range secrets {
		if secret.Mail() {
			continue
		}
		if !secret.Stream() {
			variables[secret.Key] = secret.Placeholder()
		}
		variables[secret.AddressVariable] = s.address(token, secret.Key)
	}
	return variables
}

// announce records, before a secret changes, that the project's container has
// to follow, so that it does even when the server stops in between. It returns
// the update to finish afterwards.
func (s *Service) announce(id vault.ProjectID, current map[string]vault.Secret) *containerUpdate {
	variables := s.variables(slices.Collect(maps.Values(current)), "")
	update := &containerUpdate{projectID: id, stale: slices.Collect(maps.Keys(variables))}
	s.postpone(id, update.stale)
	return update
}

// finish makes the update that announce returned, if a change got that far.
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
	left := state.Refresh[id]
	stale = append(stale, left.Stale...)
	slices.Sort(stale)
	stale = slices.Compact(stale)
	if err := s.deps.Projects.RefreshEnvironment(ctx, id, stale); err != nil && !errors.Is(err, project.ErrNotFound) {
		log.Printf("vault: update the variables of project %s, trying again later: %v", id, err)
		s.postpone(id, stale)
		return
	}
	if err := s.state.Update(func(state *vault.State) { state.Refreshed(id, left) }); err != nil {
		log.Printf("vault: record that project %s is up to date: %v", id, err)
	}
}

// postpone records that a project's variables, and removing the stale ones,
// are left to do.
func (s *Service) postpone(id vault.ProjectID, stale []string) {
	if err := s.state.Update(func(state *vault.State) { state.Postpone(id, stale) }); err != nil {
		log.Printf("vault: record that project %s is not up to date: %v", id, err)
	}
}

// address returns where the project with token sends the requests that use key.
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

// checkContainer requires that a request comes from the project's own
// container. The gateway address stands in files there, so it must be of no
// use to anyone who copies it.
func (s *Service) checkContainer(ctx context.Context, id vault.ProjectID, clientIP string) error {
	owns, err := s.containers.owns(ctx, id, clientIP)
	if errors.Is(err, project.ErrNotFound) || err == nil && !owns {
		return vault.ErrInvalidAddress
	}
	return err
}

// record writes one audit entry about a project's protected secrets.
func (s *Service) record(ctx context.Context, action string, id vault.ProjectID, meta coreaudit.Meta, err error) {
	entry := coreaudit.Entry{
		Action: action, ProjectID: string(id), Meta: meta, OK: err == nil,
		Target: coreaudit.Target{Type: coreaudit.TargetSecret},
	}
	entry.Target.ID, _ = meta["key"].(string)
	if err != nil {
		entry.Error = err.Error()
	}
	s.deps.Audit.Record(ctx, entry)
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

// Stream authorizes a project connection before upgrading HTTP. A change to
// this login cancels the session, including while it connects upstream.
func (s *Service) Stream(ctx context.Context, token, key, ip string, upgrade func() (net.Conn, error)) error {
	if s.deps.Streams == nil || !fromThisServer(ip) {
		return vault.ErrInvalidAddress
	}
	id, err := s.signer.project(token)
	if err != nil {
		return err
	}
	if err = s.checkContainer(ctx, id, ip); err != nil {
		return err
	}
	return s.stream(ctx, token, id, key, "", upgrade)
}

// stream uses the same protected handshake and revocation path for both entry points.
func (s *Service) stream(ctx context.Context, token string, id project.ID, key, app string, upgrade func() (net.Conn, error)) error {
	ctx, call := s.calls.begin(ctx, token, id, key)
	defer s.calls.end(call)
	login, value, err := s.repo.Reveal(ctx, id, key)
	if err != nil {
		return err
	}
	if !login.Stream() {
		return vault.ErrMethod
	}
	if !s.calls.countChange(id) {
		return vault.ErrTooManyChanges
	}
	client, err := upgrade()
	if err != nil {
		return vault.ErrInvalidRequest
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	err = s.deps.Streams.Serve(ctx, client, login, value)
	s.auditUse(ctx, id, login, "connect", app, err)
	// HTTP has switched protocols. Never write an HTTP error to this stream.
	return nil
}

// applicationAllowed rechecks the signed-in actor's grant on each operation.
// Permission to use a project app is independent of permission to edit logins.
func (s *Service) applicationAllowed(ctx context.Context, id project.ID, app, action string) bool {
	actor, ok := coreaccess.ActorFromContext(ctx)
	return ctx.Err() == nil && ok && !actor.IsSystem() && actor.Email != "" &&
		project.ValidID(id) && app != "" && s.deps.Authorizer != nil &&
		s.deps.Authorizer.Require(ctx, coreaccess.Check{
			Permission: applicationsservice.PermissionKey(app, action),
			Scope:      coreaccess.ProjectScope(string(id)),
		}) == nil
}

// ApplicationList lists usable names without management data or gateway URLs.
func (s *Service) ApplicationList(ctx context.Context, projectID, app string) ([]api.SecretInfo, error) {
	id := project.ID(projectID)
	if !s.applicationAllowed(ctx, id, app, applications.ReservedActionProjectUse) {
		return nil, api.ErrSecretUnavailable
	}
	list, err := s.repo.List(ctx, id)
	if err != nil {
		return nil, api.ErrSecretUnavailable
	}
	out := make([]api.SecretInfo, 0, len(list))
	for _, login := range list {
		info := api.SecretInfo{Key: login.Key, Protocol: login.Protocol, Username: login.Username, Database: login.Database, Revision: login.Revision}
		if login.Protocol == "" {
			info.Protocol, info.Placeholder = "http", login.Placeholder()
		}
		out = append(out, info)
	}
	return out, nil
}

// ApplicationHTTP uses the same site, substitution and response filtering as
// the container gateway. Never return provider errors or partial responses.
func (s *Service) ApplicationHTTP(ctx context.Context, projectID, app string, in api.SecretHTTPRequest) (out api.SecretHTTPResponse, err error) {
	id := project.ID(projectID)
	if !s.applicationAllowed(ctx, id, app, applications.ReservedActionProjectUse) ||
		s.deps.Upstream == nil || !vault.ValidVariable(in.Key) || in.Method == "" || len(in.Body) > vault.ApplicationBodyLimit {
		return out, api.ErrSecretUnavailable
	}
	ctx, call := s.calls.begin(ctx, "", id, in.Key)
	defer s.calls.end(call)
	defer func() { s.auditUse(ctx, id, vault.Secret{Key: in.Key}, "request", app, err) }()
	response, err := s.forwardHTTP(ctx, call, Request{
		Method: in.Method, Path: in.Path, RawQuery: in.RawQuery, Header: in.Header,
		Body: io.NopCloser(bytes.NewReader(in.Body)), ContentLength: int64(len(in.Body)),
	})
	if err != nil {
		return out, api.ErrSecretUnavailable
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, vault.ApplicationBodyLimit+1))
	if err != nil || len(body) > vault.ApplicationBodyLimit || ctx.Err() != nil {
		return out, api.ErrSecretUnavailable
	}
	return api.SecretHTTPResponse{Status: response.Status, Header: response.Header, Body: body}, nil
}

// ApplicationDial gives the app just the client end of the vault's local
// protocol handshake. The saved login never crosses the connection.
func (s *Service) ApplicationDial(ctx context.Context, projectID, app, key string) (net.Conn, error) {
	id := project.ID(projectID)
	if !s.applicationAllowed(ctx, id, app, applications.ReservedActionProjectUse) ||
		s.deps.Streams == nil || !vault.ValidVariable(key) {
		return nil, api.ErrSecretUnavailable
	}
	ready := make(chan net.Conn, 1)
	go func() {
		defer close(ready)
		_ = s.stream(ctx, "", id, key, app, func() (net.Conn, error) {
			client, server := net.Pipe()
			ready <- client
			return server, nil
		})
	}()
	conn := <-ready
	if conn == nil {
		return nil, api.ErrSecretUnavailable
	}
	return conn, nil
}

// ApplicationMail is called only by the host with its authenticated application,
// project and actor. The application cannot supply a destination or credentials.
func (s *Service) ApplicationMail(ctx context.Context, projectID, appID string, in api.MailRequest) (api.MailResult, error) {
	id := project.ID(projectID)
	var result api.MailResult
	if s.deps.Mail == nil || !s.applicationAllowed(ctx, id, appID, applications.ReservedActionProjectUse) ||
		in.Action == "send" && !s.applicationAllowed(ctx, id, appID, "send") {
		return result, api.ErrMailUnavailable
	}
	if in.Action == "accounts" {
		list, err := s.repo.List(ctx, id)
		if err != nil {
			return result, api.ErrMailUnavailable
		}
		for _, login := range list {
			if login.Mail() {
				result.Accounts = append(result.Accounts, api.MailAccount{ID: login.Key, Address: login.Username, Protocol: login.Protocol, Revision: login.Revision})
			}
		}
		return result, nil
	}
	ctx, call := s.calls.begin(ctx, "", id, in.Account)
	defer s.calls.end(call)
	login, value, err := s.repo.Reveal(ctx, id, in.Account)
	if err != nil || !login.Mail() || in.Revision == "" || login.Revision != in.Revision {
		return result, api.ErrMailUnavailable
	}
	switch in.Action {
	case "archive", "trash":
		if login.Protocol == "smtp" || !s.applicationAllowed(ctx, id, appID, "organize") || !s.calls.countChange(id) {
			return result, api.ErrMailUnavailable
		}
	case "list", "thread", "message":
		if login.Protocol == "smtp" {
			return result, api.ErrMailUnavailable
		}
	case "send":
		if login.Protocol == "imap" || !s.calls.countChange(id) {
			return result, api.ErrMailUnavailable
		}
	default:
		return result, api.ErrMailUnavailable
	}
	result, err = s.deps.Mail.Do(ctx, login, value, in)
	s.auditUse(ctx, id, login, in.Action, appID, err)
	if err != nil {
		return api.MailResult{}, api.ErrMailUnavailable
	}
	return result, nil
}

// auditUse keeps only destination metadata and a generic outcome. Provider
// errors may include credentials, message contents or queries.
func (s *Service) auditUse(ctx context.Context, id project.ID, login vault.Secret, action, appID string, err error) {
	if err != nil {
		err = vault.ErrUpstream
	}
	port := login.Port
	if action == "send" && login.Protocol == "email" {
		port = login.SMTPPort
	}
	site, protocol := fmt.Sprintf("%s:%d", login.Host, port), login.Protocol
	if protocol == "" {
		site, protocol = login.BaseURL, "http"
	}
	meta := coreaudit.Meta{
		"key": login.Key, "site": site, "protocol": protocol, "operation": action,
	}
	if appID != "" {
		meta["appId"] = appID
	}
	s.record(ctx, coreaudit.ActionProjectProtectedSecretUse, id, meta, err)
}
