package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"

	output "github.com/futrx-com/remote.futrx.com/internal/core/output"
	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// accountStore is the bridge's half of the saved accounts of a harness's
// first sign-in method, a pasted-code or device-code login kept in files. Through the
// adapter's AccountKeeper it reads and writes one account's login in the
// host CLI home, asks the CLI whether a login is usable in a private home,
// and places a saved login in the isolated home a run, a login, or a
// plan-limit read uses. service/auth's AccountService owns the accounts.
type accountStore struct {
	keeper   adapter.AccountKeeper
	manifest adapter.Manifest
	method   adapter.SignInMethod
	host     service.HostEnvironment
	// signIn runs the method's login command, for the host and for account
	// logins.
	signIn *hostSignIn
	// accounts is the service the store serves, set once it is open.
	accounts *auth.AccountService
}

// accountLoginFlow runs an account login through the method's sign-in,
// writing to a private home; the sign-in service hands its outcome to
// AccountService.FinishLogin.
type accountLoginFlow struct {
	store *accountStore
}

// accountLogin is one account login running in the private home home,
// inside the folder root that is removed afterwards.
type accountLogin struct {
	store *accountStore
	root  string
	home  string
}

// accountHome is the isolated CLI home a run on a saved account uses: the
// home on the host and in a project container, where the login is kept on
// the host, and how it is copied into the container and back.
type accountHome struct {
	host        string
	container   string
	files       loginFiles
	credentials provisioning.CredentialSpec
}

var (
	_ auth.AccountCredentials = (*accountStore)(nil)
	_ auth.AccountLoginFlow   = accountLoginFlow{}
	_ auth.AccountLogin       = (*accountLogin)(nil)
)

// newAccountStore returns the account store of manifest's first sign-in
// method, whose logins signIn runs.
func newAccountStore(keeper adapter.AccountKeeper, manifest adapter.Manifest, host service.HostEnvironment, signIn *hostSignIn) *accountStore {
	return &accountStore{keeper: keeper, manifest: manifest, method: manifest.Auth.Methods[0], host: host, signIn: signIn}
}

// ReadHost returns the login the host CLI home holds. The error wraps
// os.ErrNotExist when the host is signed out.
func (s *accountStore) ReadHost() (json.RawMessage, error) {
	login, err := s.readLogin(hostLoginFiles(s.manifest, s.method, s.host))
	if errors.Is(err, adapter.ErrNotSignedIn) {
		return nil, fmt.Errorf("%w: %w", err, os.ErrNotExist)
	}
	return login, err
}

// WriteHost makes login the host CLI's, keeping everything else in its
// credential files.
func (s *accountStore) WriteHost(login json.RawMessage) error {
	return s.writeLogin(hostLoginFiles(s.manifest, s.method, s.host), login)
}

// Validate places login in a private home, asks the CLI there whether it
// is usable, and returns the account it signs in as with the login as the
// CLI left it, refreshed or not.
func (s *accountStore) Validate(ctx context.Context, login json.RawMessage) (auth.ValidatedAccount, error) {
	root, home, err := s.privateHome("validate")
	if err != nil {
		return auth.ValidatedAccount{}, fmt.Errorf("prepare %s validation: %w", s.manifest.Label, err)
	}
	defer os.RemoveAll(root)
	files := homeLoginFiles(s.method, home)
	if err := s.writeLogin(files, login); err != nil {
		return auth.ValidatedAccount{}, err
	}
	profile, err := s.keeper.DescribeAccount(ctx, adapter.Login{Method: s.method.ID, Machine: s.machine(home, root)})
	if err != nil {
		return auth.ValidatedAccount{}, err
	}
	refreshed, err := s.readLogin(files)
	if err != nil {
		return auth.ValidatedAccount{}, fmt.Errorf("read the refreshed %s login: %w", s.manifest.Label, err)
	}
	return auth.ValidatedAccount{Email: profile.Email, PlanType: profile.Plan, Credential: refreshed}, nil
}

// Identity returns the identifiers the adapter reads from login.
func (s *accountStore) Identity(login json.RawMessage) auth.AccountIdentity {
	return auth.AccountIdentity(s.keeper.AccountIdentity(s.method.ID, login))
}

// readLogin returns the login files hold, as the adapter reads it.
func (s *accountStore) readLogin(files loginFiles) (json.RawMessage, error) {
	contents, err := files.read()
	if err != nil {
		return nil, err
	}
	return s.keeper.ReadLogin(s.method.ID, contents)
}

// writeLogin puts login in files, keeping everything else in them.
func (s *accountStore) writeLogin(files loginFiles, login json.RawMessage) error {
	contents, err := files.read()
	if err != nil {
		return err
	}
	updated, err := s.keeper.WriteLogin(s.method.ID, contents, login)
	if err != nil {
		return err
	}
	return files.write(updated)
}

// privateHome creates a private temporary folder named for purpose, with a
// CLI home inside, and returns both. The caller removes the folder.
func (s *accountStore) privateHome(purpose string) (string, string, error) {
	root, err := os.MkdirTemp("", "remote-"+string(s.manifest.ID)+"-"+purpose+"-*")
	if err != nil {
		return "", "", err
	}
	home := filepath.Join(root, s.manifest.Home.Dir)
	if err := os.Chmod(root, corestorage.DirMode); err != nil {
		_ = os.RemoveAll(root)
		return "", "", err
	}
	if err := os.MkdirAll(home, corestorage.DirMode); err != nil {
		_ = os.RemoveAll(root)
		return "", "", err
	}
	return root, home, nil
}

// machine returns a host Machine with the CLI home home, starting commands
// in workDir, with the environment of a login kept there.
func (s *accountStore) machine(home, workDir string) *Machine {
	environment := homeEnvironment(s.host.Variables(), s.manifest, s.method, home)
	machine := NewMachine(harnessruntime.Target{Dir: workDir, Env: environment}, s.manifest.Install.Binary, home, workDir)
	machine.reserve(s.manifest, s.method)
	return machine
}

// homeFor creates, or reuses, the isolated home of saved for req, which is
// one per account, project, and native conversation, so a fork resumes the
// home its source session is in. It writes the saved login into it, keeping
// the home's other files, and links the default home's shared entries
// (Home.Shared) into it.
//
// A home the hand-written Codex provider made kept the CLI home one folder
// down, named Home.Dir, with the login and the conversation's sessions in
// it; where that folder holds the login it is the home, so the
// conversation goes on in it.
func (s *accountStore) homeFor(req service.RunRequest, saved auth.RunCredential) (*accountHome, error) {
	conversation := req.NativeConversationID
	if conversation == "" {
		conversation = req.ConversationID
	}
	scope := harnessruntime.AccountHomeScope(saved.AccountID, req.ProjectID, conversation)
	sharedHome := hostCLIHome(s.manifest, s.host)
	home := &accountHome{
		host:      filepath.Join(sharedHome, accountHomesDir, scope),
		container: path.Join(containerHome(s.manifest), accountHomesDir, scope),
	}
	if legacy := filepath.Join(home.host, s.manifest.Home.Dir); s.manifest.Home.Dir != "" && len(s.method.Credentials.Files) > 0 {
		if info, err := os.Lstat(filepath.Join(legacy, s.method.Credentials.Files[0])); err == nil && info.Mode().IsRegular() {
			home.host, home.container = legacy, path.Join(home.container, s.manifest.Home.Dir)
		}
	}
	if err := os.MkdirAll(home.host, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create isolated %s account home: %w", s.manifest.Label, err)
	}
	if err := os.Chmod(home.host, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("secure isolated %s account home: %w", s.manifest.Label, err)
	}
	home.files = homeLoginFiles(s.method, home.host)
	if err := s.writeLogin(home.files, saved.Credential); err != nil {
		return nil, fmt.Errorf("place the %s account's login: %w", s.manifest.Label, err)
	}
	if err := linkShared(home.host, sharedHome, s.manifest.Home.Shared); err != nil {
		return nil, err
	}
	home.credentials = provisioning.CredentialSpec{
		Name: string(s.manifest.ID) + "-run-account", HostDir: home.host, ContainerDir: home.container,
	}
	for _, file := range s.method.Credentials.Files {
		home.credentials.Files = append(home.credentials.Files, provisioning.CredentialFile{
			HostPath: home.files.paths[file], ContainerPath: path.Join(home.container, file), Mode: credentialFileMode,
			PushRequired: true, PullRequired: true, HostAuthoritative: true,
		})
	}
	return home, nil
}

// Reset makes way for a new account login (hostSignIn.resetLogin).
func (f accountLoginFlow) Reset(ctx context.Context) error {
	return f.store.signIn.resetLogin(ctx)
}

// Prepare creates the private home one account login writes to.
func (f accountLoginFlow) Prepare() (auth.AccountLogin, error) {
	root, home, err := f.store.privateHome("login")
	if err != nil {
		return nil, err
	}
	return &accountLogin{store: f.store, root: root, home: home}, nil
}

// Start starts the method's login and returns its state, with the sign-in
// link, and the code, to show.
func (f accountLoginFlow) Start(ctx context.Context) (auth.LoginSnapshot, error) {
	return f.store.signIn.startLogin(ctx)
}

// Env returns base for the login command: pointed at the private home,
// without the variables that would override the login, and with the
// method's login variables.
func (l *accountLogin) Env(base []string) []string {
	environment := homeEnvironment(base, l.store.manifest, l.store.method, l.home)
	for _, entry := range l.store.method.Login.Env {
		environment = setVariable(environment, entry)
	}
	return environment
}

// Finish reads the login the command wrote to the private home, then
// removes the home. A failed command, or one that saved no login, returns
// why, with the command's last words.
func (l *accountLogin) Finish(exitErr error, loginOutput string) (json.RawMessage, error) {
	defer l.Abort()
	binary := l.store.manifest.Install.Binary
	if exitErr != nil && !errors.Is(exitErr, context.Canceled) {
		return nil, l.failure(fmt.Sprintf("%s login failed: %s", binary, output.TruncateHead(exitErr.Error(), loginErrorBytes)), loginOutput)
	}
	files := homeLoginFiles(l.store.method, l.home)
	login, err := l.store.readLogin(files)
	if errors.Is(err, adapter.ErrNotSignedIn) {
		written := files.paths[files.names[0]]
		return nil, l.failure(fmt.Sprintf("%s login completed without writing credentials to %s", l.store.manifest.Label, written), loginOutput)
	}
	if err != nil {
		return nil, l.failure(fmt.Sprintf("read %s login credential: %s", l.store.manifest.Label, output.TruncateHead(err.Error(), loginErrorBytes)), loginOutput)
	}
	return login, nil
}

// Abort removes the private home and everything written to it.
func (l *accountLogin) Abort() {
	_ = os.RemoveAll(l.root)
}

// failure returns message with the CLI's own last words, which usually say
// why no login was saved.
func (l *accountLogin) failure(message, loginOutput string) error {
	if loginOutput != "" {
		message += "; " + l.store.manifest.Install.Binary + " output: " + loginOutput
	}
	return errors.New(message)
}

// linkShared links each of entries in sharedHome into home, skipping one
// sharedHome lacks or home already has, so an isolated home keeps the
// user's settings.
func linkShared(home, sharedHome string, entries []string) error {
	for _, name := range entries {
		target := filepath.Join(sharedHome, name)
		if _, err := os.Lstat(target); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("inspect shared %s: %w", name, err)
		}
		link := filepath.Join(home, name)
		if _, err := os.Lstat(link); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect isolated %s: %w", name, err)
		}
		if err := os.MkdirAll(filepath.Dir(link), corestorage.DirMode); err != nil {
			return err
		}
		if err := os.Symlink(target, link); err != nil {
			return fmt.Errorf("link shared %s: %w", name, err)
		}
	}
	return nil
}

// linkSharedInContainer returns the command that, inside a container, links
// each of entries in sharedHome into home, as linkShared does, and then
// runs name with args.
func linkSharedInContainer(id service.ProviderID, home, sharedHome string, entries []string, name string, args []string) (string, []string) {
	wrapped := []string{"-c", linkSharedScript, "remote-" + string(id) + "-account", home, sharedHome, fmt.Sprint(len(entries))}
	wrapped = append(wrapped, entries...)
	wrapped = append(wrapped, name)
	return "sh", append(wrapped, args...)
}
