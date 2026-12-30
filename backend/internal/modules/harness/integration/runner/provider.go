package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"log"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/tiktoken"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// provider is the service.Provider the bridge builds for one adapter. A
// turn is granted a login (access), prepared on the host or in a project
// container, in the default CLI home or a saved account's isolated one, and
// run through a Session; a login it refreshed is copied back afterwards.
// Capabilities, history, and compaction come from the adapter.
type provider struct {
	harness       adapter.RemoteHarnessAdapter
	manifest      adapter.Manifest
	globalOptions module.GlobalOptions
	// method is the first sign-in method, the one runs use, or none.
	method   adapter.SignInMethod
	signedIn func() bool
	host     service.HostEnvironment
	projects service.ProjectPreparer
	assets   provisioning.RuntimeAssetProvisioner
	access   access
	// store keeps the saved accounts' logins, or is nil without them.
	store *accountStore
	// lastCatalog holds an immutable probe per saved login. A second
	// user's discovery must not evict the first user's busy fallback.
	lastCatalog sync.Map // account ID -> accountCatalog
	// keys are an api-key method's keys, or nil.
	keys *auth.APIKeyService
	// binary is the CLI command inside a project container.
	binary string
	// collector copies credentials out of project containers; credentials
	// is the default login it copies back, when runs refresh it.
	collector   provisioning.CredentialCollector
	credentials provisioning.CredentialSpec
	syncTimeout time.Duration
	// writing lets one run at a time copy a login back.
	writing sync.Mutex
	homes   projectHomes
	// tokens counts the manifest tokenizer's tokens once loading has run,
	// or is nil when it has none or loading failed.
	loadTokens sync.Once
	tokens     compaction.TokenCounter
}

// accountCatalog binds the last live model list to the saved login that
// produced it. Managed discovery uses the same host login across projects.
type accountCatalog struct {
	scope string
	caps  service.Capabilities
}

// turn is one run from its grant to its copy-back.
type turn struct {
	scope  string
	shared *projectHome
	req    service.RunRequest
	emit   func(service.Event)
	grant  grant
	// home is the saved account's isolated CLI home, or nil on the default
	// login.
	home    *accountHome
	target  harnessruntime.Target
	binary  string
	run     adapter.Run
	spec    adapter.LaunchSpec
	login   adapter.Login
	tempDir string
}

var (
	_ service.Provider            = (*provider)(nil)
	_ service.HistoryInputAdapter = (*provider)(nil)
	_ service.SkillSource         = (*provider)(nil)
	_ compaction.Integration      = (*provider)(nil)
)

// sessionIDPattern is the shape of a native session ID the bridge looks for
// in an account home.
var sessionIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// newProvider returns the provider of harness, whose manifest is manifest,
// built from deps and the validated profile: its CLI command runs in
// project containers, and its credentials are what a project run copies
// back when the sign-in method's runs refresh the login. store keeps the
// saved accounts' logins, or is nil without them.
func newProvider(harness adapter.RemoteHarnessAdapter, manifest adapter.Manifest, host service.HostEnvironment, deps module.Dependencies, profile provisioning.Profile, store *accountStore, signIn *hostSignIn) *provider {
	keys := signIn.keys
	p := &provider{
		keys:          keys,
		signedIn:      signIn.signedIn,
		method:        signIn.method,
		harness:       harness,
		manifest:      manifest,
		globalOptions: deps.GlobalOptions,
		host:          host,
		projects:      deps.ProjectPreparer,
		assets:        deps.RuntimeAssets,
		access:        access{projectScoped: manifest.Home.ProjectScoped, provider: manifest.ID, authorizer: deps.AccountAuthorizer},
		store:         store,
		binary:        profile.CLI.Binary,
		collector:     deps.CredentialCollector,
		credentials:   profile.Credentials.Clone(),
		syncTimeout:   deps.CredentialSyncTimeout,
	}
	if store != nil {
		p.access.accounts = store.accounts
	}
	if keys != nil {
		p.access.keys, p.access.method = keys, p.method
		label := p.method.Key.Fields[0].Label
		p.access.noKey = fmt.Errorf("%w: %s is not configured; add it in Settings → Harnesses", ErrNoAPIKey, label)
	}
	return p
}

// ID returns the harness's ID.
func (p *provider) ID() service.ProviderID {
	return p.manifest.ID
}

// Run runs one turn of req and reports its events to emit, each stamped
// with the saved account the turn runs on. A context operation calls the
// adapter's ContextExporter instead of a turn. The caller must be allowed
// to use the login, before and again after the turn is prepared; a resume
// that may only continue in its account's isolated home must find its
// session there. After execution, a login the CLI rotated is
// copied back; a failure there is only logged.
func (p *provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	if emit == nil {
		emit = func(service.Event) {}
	}
	if req.Provider == "" {
		req.Provider = p.manifest.ID
	}
	// Resolve and pin the actual assignment before touching a credential.
	var scope string
	if owners, ok := p.access.authorizer.(*auth.Ownership); ok && (p.store != nil || p.keys != nil) {
		if req.AccountID == "" {
			id, err := owners.Select(ctx, p.manifest.ID, p.savedAccounts())
			if err != nil {
				return err
			}
			req.AccountID = id
		}
		runCtx, assigned, end, err := owners.BeginUse(ctx, p.manifest.ID, req.AccountID)
		if err != nil {
			return err
		}
		defer end()
		ctx, scope = runCtx, assigned
	}
	granted, err := p.access.acquire(ctx, &req)
	if err != nil {
		return err
	}
	defer granted.release()
	t := &turn{scope: scope, req: req, emit: harnessruntime.EmitForAccount(emit, granted.accountID), grant: granted}
	defer t.removeTempDir(ctx)
	if granted.account != nil {
		t.scope = p.store.homeScope(req, granted.accountID, scope)
		if p.manifest.Home.ProjectScoped && req.ProjectID != "" {
			var releaseHome func()
			t.shared, releaseHome = p.homes.acquire(t.scope)
			defer releaseHome()
		}
	}
	if err := t.shared.prepare(ctx, p, t); err != nil {
		return err
	}
	if err := granted.recheck(ctx); err != nil {
		return err
	}
	if t.req.RequireAccountHome {
		if err := p.verifySession(ctx, t); err != nil {
			return err
		}
	}
	if t.home != nil && granted.account.AccessOnly {
		stop, err := p.store.accounts.WatchAccess(ctx, *granted.account, func(ctx context.Context, previous, next auth.RunCredential) error {
			if t.shared != nil {
				return t.shared.publishAccess(ctx, p, t)
			}
			return p.updateAccess(ctx, t, previous, next)
		})
		if err != nil {
			return err
		}
		defer stop()
	}
	err = p.execute(ctx, t)
	if err == nil || (t.home != nil && p.method.Credentials.Refreshed) {
		p.copyBack(t)
	}
	return err
}

// savedAccounts returns the snapshot used by this harness for both
// discovery and chat defaults. The runner rechecks the actual grant.
func (p *provider) savedAccounts() auth.AccountsSnapshot {
	if p.store != nil {
		return p.store.accounts.AccountsSnapshot()
	}
	if p.keys != nil {
		return p.keys.AccountsSnapshot()
	}
	return auth.AccountsSnapshot{}
}

// Capabilities asks the adapter for the catalog of the host or the container
// req names, giving it a Machine there. A project whose runs use the host's
// login (projectsUseHostLogin) gets the host's catalog.
func (p *provider) Capabilities(ctx context.Context, req service.CapabilityRequest) (service.Capabilities, error) {
	if p.method.Credentials.OfflineDiscovery {
		return p.fallbackCatalog(ctx, nil)
	}
	var selected string
	owners, managed := p.access.authorizer.(*auth.Ownership)
	if managed && (p.store != nil || p.keys != nil) {
		var err error
		selected, err = owners.Select(ctx, p.manifest.ID, p.savedAccounts())
		if err != nil {
			return p.fallbackCatalog(ctx, nil)
		}
	}
	if p.method.Kind == adapter.AuthImported && p.store == nil {
		return p.fallbackCatalog(ctx, adapter.ErrNotSignedIn)
	}
	if p.store != nil && (p.method.Credentials.Exclusive || managed) {
		if !managed {
			selected = p.store.accounts.AccountsSnapshot().ActiveAccountID
		}
		if p.method.Kind == adapter.AuthImported {
			return p.importedCatalog(ctx, selected)
		}
		return p.managedCatalog(ctx, selected)
	}
	var machine *Machine
	if strings.TrimSpace(req.ContainerName) == "" || p.projectsUseHostLogin() {
		// Probes start in the user's home: the CLI home may not exist yet.
		machine = hostMachine(p.manifest, p.method, p.host, p.host.Home)
	} else {
		target := harnessruntime.Target{Container: &harnessruntime.ContainerCommandSpec{
			ContainerName: req.ContainerName, PrefixEnvironment: p.containerPrefix(containerHome(p.manifest), false),
		}}
		machine = p.machine(target, p.binary, containerHome(p.manifest), service.ProjectWorkspacePath)
	}
	login := adapter.Login{Method: p.method.ID, Machine: machine}
	if p.keys != nil {
		if managed {
			credential, ok, err := p.keys.APIKeyForRun(ctx, selected)
			if err != nil || !ok {
				return p.fallbackCatalog(ctx, nil)
			}
			login.AccountID = credential.AccountID
			login.Keys = methodKeys(p.method, credential.Key)
		} else {
			key, _ := p.keys.APIKey()
			login.Keys = methodKeys(p.method, key)
		}
	}
	caps, err := p.harness.Capabilities(ctx, login)
	if caps.Provider == "" {
		caps.Provider = p.manifest.ID
	}
	return caps, err
}

// importedCatalog discovers each assigned vendor once, starting with the
// caller's default. The picker filters the combined list on account changes.
// Every probe uses its own access-only home and can overlap active chats.
func (p *provider) importedCatalog(ctx context.Context, selected string) (service.Capabilities, error) {
	if selected == "" {
		return p.fallbackCatalog(ctx, adapter.ErrNotSignedIn)
	}
	accounts := p.savedAccounts().Items
	if i := slices.IndexFunc(accounts, func(a auth.Account) bool { return a.ID == selected }); i > 0 {
		accounts[i], accounts[0] = accounts[0], accounts[i]
	}
	seen := map[string]bool{}
	var merged service.Capabilities
	var failure error
	for _, item := range accounts {
		if item.ModelProvider == "" || seen[item.ModelProvider] || p.store.accounts.RequireRunAccess(ctx, item.ID) != nil {
			continue
		}
		var caps service.Capabilities
		var err error
		if setupErr := p.probeAccount(ctx, item.ID, "catalog", func(l adapter.Login) { caps, err = p.harness.Capabilities(ctx, l) }); setupErr != nil {
			err = setupErr
		}
		if err != nil || caps.Source != service.CapabilitySourceLive {
			failure = err
			continue
		}
		seen[item.ModelProvider] = true
		if merged.Provider == "" {
			merged = caps
			continue
		}
		for _, model := range caps.Models {
			if model.ID != "" {
				merged.Models = append(merged.Models, model)
			}
		}
	}
	if merged.Provider == "" {
		return p.fallbackCatalog(ctx, failure)
	}
	return merged, nil
}

// managedCatalog never starts a probe inside a project with an independent
// copy of a rotating login. A busy saved login can reuse its last model list.
func (p *provider) managedCatalog(ctx context.Context, id string) (service.Capabilities, error) {
	var caps service.Capabilities
	var err error
	scope := p.catalogScope(ctx)
	read := func(login adapter.Login) {
		caps, err = p.harness.Capabilities(ctx, login)
		if id != "" && err == nil && caps.Source == service.CapabilitySourceLive {
			p.lastCatalog.Store(id, accountCatalog{scope: scope, caps: caps.Clone()})
		}
	}
	var started bool
	if id == "" {
		started = p.store.accounts.WithIdleHostLogin("", func() {
			read(adapter.Login{Method: p.method.ID, Machine: hostMachine(p.manifest, p.method, p.host, p.host.Home)})
		})
	} else {
		started = p.store.accounts.WithIdleIsolatedAccount(id, func() {
			if setupErr := p.probeAccount(ctx, id, "catalog", read); setupErr != nil {
				caps, err = p.fallbackCatalog(ctx, setupErr)
			}
		})
	}
	if !started {
		return p.busyCatalog(ctx, id)
	}
	if caps.Provider == "" {
		caps.Provider = p.manifest.ID
	}
	return caps, err
}

// catalogScope invalidates a previous grantee's catalog on reassignment.
func (p *provider) catalogScope(ctx context.Context) string {
	if owners, ok := p.access.authorizer.(*auth.Ownership); ok {
		return owners.CacheScope(ctx)
	}
	return ""
}

// busyCatalog keeps the login reserved for its current owner. Never offer
// another account's models or let a stale list correct saved preferences.
func (p *provider) busyCatalog(ctx context.Context, id string) (service.Capabilities, error) {
	var caps service.Capabilities
	entry, _ := p.lastCatalog.Load(id)
	if last, ok := entry.(accountCatalog); ok && last.scope == p.catalogScope(ctx) {
		if err := p.store.accounts.RequireRunAccess(ctx, id); err != nil {
			return p.fallbackCatalog(ctx, err)
		}
		caps = last.caps.Clone()
		caps.Warning = "Account busy. Using saved models and retrying."
	} else {
		caps, _ = p.fallbackCatalog(ctx, auth.ErrAccountInUse)
		caps.Warning = "Account busy. Retrying automatically."
	}
	caps.Provider = p.manifest.ID
	caps.Source = service.CapabilitySourceFallback
	caps.RefreshPending = true
	return caps, auth.ErrAccountInUse
}

// fallbackCatalog gives the adapter no CLI to start. Keep its built-in
// choices available while a live catalog cannot safely be read.
func (p *provider) fallbackCatalog(ctx context.Context, reason error) (service.Capabilities, error) {
	caps, err := p.harness.Capabilities(ctx, adapter.Login{Method: p.method.ID})
	caps.Provider = p.manifest.ID
	if reason != nil {
		return caps, reason
	}
	return caps, err
}

// probeAccount gives a quota or model probe an isolated login under the
// caller's idle-account reservation. Reconcile before removing the home,
// including when a probe fails after the CLI renewed its token.
func (p *provider) probeAccount(ctx context.Context, id, purpose string, read func(adapter.Login)) error {
	var saved auth.RunCredential
	var err error
	var vendor string
	if p.method.Kind == adapter.AuthImported {
		var release func()
		saved, release, err = p.store.accounts.AcquireRunInHome(ctx, id, "catalog-"+randomSuffix())
		if err != nil {
			return err
		}
		defer release()
		vendor = p.harness.(adapter.ImportedLogin).ModelProvider(saved.Credential)
		if vendor == "" {
			return adapter.ErrNotSignedIn
		}
	} else {
		saved, _, err = p.store.accounts.CredentialForRun(ctx, id)
		if err != nil {
			return err
		}
	}
	root, home, err := p.store.privateHome(purpose)
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	files := homeLoginFiles(p.method, home)
	if err := p.store.writeLogin(files, saved.Credential); err != nil {
		return err
	}
	if err := p.store.placeSettings(home); err != nil {
		return err
	}
	read(adapter.Login{Method: p.method.ID, AccountID: id, Machine: p.store.machine(home, root), ModelProvider: vendor})
	if !saved.AccessOnly {
		p.captureLogin(saved, files, purpose)
	}
	return nil
}

// captureLogin uses a fresh timeout so cancellation does not discard a
// completed rotation. AccountService validates identity and rejects stale writes.
func (p *provider) captureLogin(saved auth.RunCredential, files loginFiles, operation string) {
	login, err := p.store.readLogin(files)
	if err != nil {
		log.Printf("%s[%s] read account login: %v", p.manifest.ID, operation, err)
		return
	}
	p.withTimeout(func(ctx context.Context) {
		if err := p.store.accounts.CaptureRunCredential(ctx, saved, login); err != nil {
			log.Printf("%s[%s] keep refreshed login: %v", p.manifest.ID, operation, err)
		}
	})
}

// settingsAssets returns the sign-in method's Settings files, read from the
// host's CLI home, as assets for the CLI home home in a project container,
// while the host holds the login or the run uses a saved account (account),
// and nil otherwise. The assets publish the host's copy into the container,
// where a project cannot change what the host or other projects use. A
// setting the host lacks is skipped.
func (p *provider) settingsAssets(home string, account bool) ([]provisioning.RuntimeAsset, error) {
	settings := p.method.Credentials.Settings
	if len(settings) == 0 || (!account && !loginPresent(p.manifest, p.method, p.host)) {
		return nil, nil
	}
	hostHome := hostCLIHome(p.manifest, p.host)
	assets := make([]provisioning.RuntimeAsset, 0, len(settings))
	for _, file := range settings {
		content, err := readSetting(filepath.Join(hostHome, filepath.FromSlash(file)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		target := path.Join(home, file)
		folder := path.Dir(target)
		assets = append(assets, provisioning.RuntimeAsset{
			Content: content, Path: target, Mode: credentialFileMode,
			Directory: folder, DirectoryMode: settingsFolderMode,
			HashPath: path.Join(folder, settingsHashPrefix+path.Base(target)+settingsHashSuffix),
		})
	}
	return assets, nil
}

// readSetting returns the regular file at name, up to maxSettingsBytes. A
// larger file, or one that is not a regular file, is an error.
func readSetting(name string) ([]byte, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSettingsBytes {
		return nil, fmt.Errorf("%w: %s", ErrUnusableSetting, name)
	}
	return os.ReadFile(name)
}

// projectsUseHostLogin reports whether a project's runs use the host's login,
// so a project's catalog is the host's: the login Remote holds on the host is
// copied into the container before every run, not when the container starts,
// and the host has one now. A probe in the container would see no login until
// a run copied it in, and an unavailable harness cannot start that run. The
// probe uses the host's login without copying it into the container, so the
// permission check that guards copying stays with runs.
func (p *provider) projectsUseHostLogin() bool {
	if p.credentials.Empty() || p.method.Credentials.SeedOnLaunch {
		return false
	}
	return p.signedIn()
}

// rules returns the harness's compaction rules: the manifest's, or the
// defaults when it sets none.
func (p *provider) rules() compaction.Rules {
	return p.manifest.Compaction.Rules.OrDefault()
}

// message returns the first message of req: a skill part for each skill
// selected, when the CLI takes skills, then the prompt.
func (p *provider) message(req service.RunRequest) adapter.Message {
	var message adapter.Message
	if slices.Contains(p.manifest.Input.Parts, adapter.PartSkill) {
		for _, name := range req.Skills {
			message.Parts = append(message.Parts, adapter.Part{Kind: adapter.PartSkill, Name: name})
		}
	}
	if req.Prompt != "" {
		message.Parts = append(message.Parts, adapter.Part{Kind: adapter.PartText, Text: req.Prompt})
	}
	return message
}

// SkillFolders returns the folders on the server holding the skills the
// CLI reads in a chat in the project whose workspace is at workspace, or on
// the server when workspace is empty. A project offers its own skills
// (adapter.ProjectSkillsFolder, which every CLI sees), the CLI's other
// workspace folders, and its portable folders; the server offers the CLI's
// folders in its home and in the user's home. A CLI without skills has
// none.
func (p *provider) SkillFolders(workspace string) []service.SkillFolder {
	skills := p.manifest.Skills
	if skills.Invocation == "" || skills.Invocation == adapter.SkillsNone {
		return nil
	}
	var folders []service.SkillFolder
	add := func(folder, source string) {
		if folder != "" && !slices.ContainsFunc(folders, func(f service.SkillFolder) bool { return f.Path == folder }) {
			folders = append(folders, service.SkillFolder{Path: folder, Source: source})
		}
	}
	if workspace != "" {
		add(filepath.Join(workspace, filepath.FromSlash(adapter.ProjectSkillsFolder)), service.SkillSourceProject)
	}
	for _, folder := range skills.Folders {
		relative := filepath.FromSlash(folder.Path)
		switch {
		case folder.Root == adapter.SkillRootWorkspace:
			if workspace != "" {
				add(filepath.Join(workspace, relative), service.SkillSourceProject)
			}
		case workspace != "" && !folder.Portable:
		case folder.Root == adapter.SkillRootCLIHome:
			add(filepath.Join(hostCLIHome(p.manifest, p.host), relative), service.SkillSourceUser)
		case p.host.Home != "":
			add(filepath.Join(p.host.Home, relative), service.SkillSourceUser)
		}
	}
	return folders
}

// HistoryInput uses the adapter's HistoryImporter, or quotes the history in
// the prompt.
func (p *provider) HistoryInput(history harness.History, prompt string) (string, string, error) {
	if importer, ok := p.harness.(adapter.HistoryImporter); ok {
		return importer.HistoryInput(history, prompt)
	}
	return service.PromptWithHistory(history, prompt)
}

// CompactionConfig returns the handoff settings the manifest claims, with
// the harness's compaction rules and message limit.
func (p *provider) CompactionConfig() compaction.Config {
	handoff := p.manifest.Features.Handoff
	config := compaction.Config{
		IsContextLimit: compaction.NativeLimit, NativeHistoryImport: handoff.NativeHistoryImport,
		Rules: p.rules(), MaxMessageBytes: p.manifest.Compaction.MaxMessageBytes,
	}
	if handoff.NativeCompaction {
		config.NewCompactor = compaction.NativeSession(p.Run)
	}
	if handoff.ProbeIncoming {
		config.ProbeIncoming = p.Run
	}
	if p.manifest.Compaction.Tokenizer != "" {
		config.Tokenizer = p.tokenizer
	}
	if viewer, ok := p.harness.(adapter.ImageViewer); ok {
		config.ViewsImages = viewer.ViewsImages
	}
	return config
}

// tokenizer returns the counter of the manifest's tokenizer for any of the
// CLI's models, loading it the first time, or nil when it cannot be loaded,
// which leaves a handoff estimated.
func (p *provider) tokenizer(string) compaction.TokenCounter {
	p.loadTokens.Do(func() {
		counter, err := tiktoken.Load(p.manifest.Compaction.Tokenizer)
		if err != nil {
			log.Printf("%s tokenizer: %v; handoffs are estimated", p.manifest.Label, err)
			return
		}
		p.tokens = counter
	})
	return p.tokens
}

// prepare adapts the request to what the manifest claims, places a saved
// account's login in its isolated home, prepares the host or project
// target, and asks the adapter for the launch: the Preparer first, then
// Launch, whose assets and temporary files it places.
func (p *provider) prepare(ctx context.Context, t *turn) error {
	req := &t.req
	features := p.manifest.Features
	if req.Mode == service.RunModePlan && !features.Turns.PlanMode {
		return fmt.Errorf("%w: %s", ErrPlanModeUnsupported, p.manifest.ID)
	}
	if req.Fork && !features.Sessions.Fork && !req.ExportsContext() {
		// Without native forks, a forked chat starts a fresh session.
		req.ResumeID = ""
	}
	// Context maintenance uses the adapter's own tool and budget policy.
	var values adapter.OptionValues
	if p.globalOptions != nil && len(p.manifest.Options) > 0 && !req.ExportsContext() {
		chosen, err := p.globalOptions(ctx, p.manifest.ID)
		if err != nil {
			return fmt.Errorf("read %s options: %w", p.manifest.ID, err)
		}
		values = chosen
	}
	options, err := p.manifest.Options.Resolve(values)
	if err != nil {
		return err
	}
	t.run = adapter.Run{Request: *req, Message: p.message(*req), Options: options, Compaction: p.rules()}
	if p.method.Kind == adapter.AuthImported {
		if t.grant.account == nil || !t.grant.account.AccessOnly {
			return adapter.ErrNotSignedIn
		}
		vendor := p.harness.(adapter.ImportedLogin).ModelProvider(t.grant.account.Credential)
		if vendor == "" {
			return adapter.ErrNotSignedIn
		}
		if req.Model != "" && !strings.HasPrefix(req.Model, vendor+"/") {
			return adapter.ErrInvalidInput
		}
		t.run.ModelProvider = vendor
	}
	if limit := p.manifest.Compaction.MaxMessageBytes; limit > 0 && len(req.Prompt) > limit {
		// The CLI would cut the message, losing its end: the user's request.
		return fmt.Errorf("%w: %s takes at most %d bytes in one message, and this one is %d", service.ErrPromptTransportLimit, p.manifest.Label, limit, len(req.Prompt))
	}
	if t.grant.account != nil && t.home == nil {
		if t.home, err = p.store.homeFor(*req, *t.grant.account, t.scope); err != nil {
			return err
		}
	}

	at := adapter.LaunchContext{Method: p.method.ID, AccountID: t.grant.accountID, TempDir: runTempPrefix + randomSuffix()}
	if req.ProjectID != "" && p.projects != nil {
		if err := p.prepareProject(ctx, t, &at); err != nil {
			return err
		}
	} else {
		p.prepareHost(t, &at)
	}
	p.giveKeys(t)
	if req.ExportsContext() {
		// The CLI records the folder it ran in with its links resolved, so
		// an export looking a session up by folder needs the same path.
		if resolved, err := t.target.Resolve(ctx, at.WorkDir); err == nil {
			at.WorkDir = resolved
		}
	}
	t.login = adapter.Login{Method: at.Method, AccountID: at.AccountID, Machine: p.machine(t.target, t.binary, at.Home, at.WorkDir), Keys: t.grant.keys}
	if req.ExportsContext() {
		return nil
	}

	var assets []provisioning.RuntimeAsset
	if preparer, ok := p.harness.(adapter.Preparer); ok {
		prepared, err := preparer.Prepare(ctx, t.run, t.login)
		if err != nil {
			return err
		}
		t.run, assets = prepared.Run, prepared.Assets
	}
	spec, err := p.harness.Launch(t.run, at)
	if err != nil {
		return err
	}
	if err := spec.Validate(p.manifest, t.run); err != nil {
		return err
	}
	assets = append(assets, spec.Assets...)
	if t.target.Container != nil {
		settings, err := p.settingsAssets(at.Home, t.home != nil)
		if err != nil {
			return err
		}
		assets = append(assets, settings...)
	}
	if len(assets) > 0 {
		switch {
		case t.target.Container == nil:
			return ErrAssetsNeedProject
		case p.assets == nil:
			return ErrAssetsUnavailable
		}
		if err := p.assets.Ensure(ctx, t.target.Container.ContainerName, assets); err != nil {
			return err
		}
	}
	if t.target.Container != nil {
		t.target.Container.SuffixEnvironment = append(t.target.Container.SuffixEnvironment, spec.Env...)
	} else {
		t.target.Env = append(t.target.Env, spec.Env...)
	}
	if len(spec.TempFiles) > 0 {
		// Set before writing, so a folder left half written is removed too.
		t.tempDir = at.TempDir
		if err := writeTempFiles(ctx, t.target, at.TempDir, spec.TempFiles); err != nil {
			return err
		}
	}
	t.spec = spec
	return nil
}

// giveKeys puts the keys t was granted, with the method's fixed variables,
// in the environment of t's commands: the run's own, and its Machine's. In
// a project container they travel with the run's environment, which is not
// kept in the container.
func (p *provider) giveKeys(t *turn) {
	environment := keyEnvironment(p.method, t.grant.keys)
	if len(environment) == 0 {
		return
	}
	if t.target.Container == nil {
		t.target.Env = append(t.target.Env, environment...)
		return
	}
	runtime := make(map[string]string, len(t.target.Container.RuntimeEnvironment)+len(environment))
	for name, value := range t.target.Container.RuntimeEnvironment {
		runtime[name] = value
	}
	for _, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		runtime[name] = value
	}
	t.target.Container.RuntimeEnvironment = runtime
}

// prepareProject prepares t's project container, copying in the saved
// account's login when t runs on one, and targets the CLI there.
func (p *provider) prepareProject(ctx context.Context, t *turn, at *adapter.LaunchContext) error {
	request := service.ProjectPreparationRequest{ProjectID: service.ProjectID(t.req.ProjectID), ConversationID: t.req.ConversationID}
	home := containerHome(p.manifest)
	if p.keys != nil && p.manifest.Home.ProjectScoped && t.grant.accountID != "" {
		scope := harnessruntime.AccountHomeScope(t.grant.accountID+":"+t.scope, t.req.ProjectID, "")
		home = path.Join(home, accountHomesDir, "project-"+scope)
	}
	if t.home != nil {
		credentials := t.home.credentials.Clone()
		// An empty override skips credential seeding, including the default
		// profile. An active home must never be truncated by a second launch.
		if t.shared != nil && t.shared.home != nil {
			credentials = provisioning.CredentialSpec{}
		}
		request.Credentials = &credentials
		home = t.home.container
	}
	prepared, err := p.projects.Prepare(ctx, request, t.emit)
	if err != nil {
		return err
	}
	t.target = harnessruntime.Target{Container: &harnessruntime.ContainerCommandSpec{
		ContainerName:      prepared.ContainerName,
		PrefixEnvironment:  p.containerPrefix(home, t.home != nil),
		Secrets:            withSecretEnv(prepared.Secrets, t.req.SecretEnv),
		ExcludedSecrets:    reservedVariables(p.manifest, p.method),
		RuntimeEnvironment: t.req.RuntimeEnv,
	}}
	if t.home != nil && (len(p.manifest.Home.Shared) > 0 || p.manifest.Home.ViaHOME) {
		accountHome, sharedHome, shared := t.home.container, containerHome(p.manifest), p.manifest.Home.Shared
		t.target.Wrap = func(name string, args []string) (string, []string) {
			if len(shared) > 0 {
				name, args = linkSharedInContainer(p.manifest.ID, accountHome, sharedHome, shared, name, args)
			}
			if p.manifest.Home.ViaHOME {
				name, args = linkUserHomeInContainer(p.manifest.ID, userHomeOf(p.manifest, accountHome, path.Dir), containerUserHome, topFolder(p.manifest.Home.Dir), name, args)
			}
			return name, args
		}
	}
	t.binary = p.binary
	at.Scope, at.WorkDir, at.Home = adapter.ScopeProject, service.ProjectWorkspacePath, home
	return nil
}

// withSecretEnv returns the project's secrets followed by the variables of its
// protected ones, in name order. The later of two equal names wins.
func withSecretEnv(secrets []service.ProjectSecret, variables map[string]string) []service.ProjectSecret {
	out := slices.Clone(secrets)
	for _, name := range slices.Sorted(maps.Keys(variables)) {
		out = append(out, service.ProjectSecret{Key: name, Value: variables[name]})
	}
	return out
}

// prepareHost targets the CLI on the host, in the request's folder, in the
// default home or t's isolated account home.
func (p *provider) prepareHost(t *turn, at *adapter.LaunchContext) {
	cwd := t.req.Cwd
	if cwd == "" {
		cwd = p.host.Home
	}
	if cwd == "" {
		cwd = containerUserHome
	}
	environment := cliEnvironment(p.host.Variables(), p.manifest, p.method, p.host)
	home := hostCLIHome(p.manifest, p.host)
	if t.home != nil {
		environment = homeEnvironment(p.host.Variables(), p.manifest, p.method, t.home.host)
		home = t.home.host
	}
	t.target = harnessruntime.Target{Dir: cwd, Env: service.WithRuntimeEnvironment(environment, t.req.RuntimeEnv)}
	t.binary = p.manifest.Install.Binary
	at.Scope, at.WorkDir, at.Home = adapter.ScopeHost, cwd, home
}

// verifySession returns harness.ErrUnverifiedSession unless the session t
// resumes is in t's isolated account home, where the CLI will run: no other
// home is searched.
func (p *provider) verifySession(ctx context.Context, t *turn) error {
	if t.home == nil || p.store == nil || !sessionIDPattern.MatchString(t.req.ResumeID) {
		return harness.ErrUnverifiedSession
	}
	for _, pattern := range p.store.keeper.SessionFiles(t.req.ResumeID) {
		matches, err := t.login.Machine.Glob(ctx, pattern)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("check saved conversation: %w", err)
		}
		if len(matches) > 0 {
			return nil
		}
	}
	return harness.ErrUnverifiedSession
}

// execute runs the prepared turn: a context export through the adapter's
// ContextExporter, or the CLI through a Session whose events reach the chat.
// A cancelled request returns nil, as a stopped run is not a failure.
func (p *provider) execute(ctx context.Context, t *turn) error {
	if t.req.ExportsContext() {
		return p.export(ctx, t)
	}
	events := newTranslator(t.emit, p.manifest.ID, t.req.ConversationID, p.method.Instructions)
	program := t.binary
	if t.spec.Program != "" {
		program = t.spec.Program
	}
	// The session stops the process when ctx ends, after letting a CLI that
	// takes interrupts end its turn.
	command := t.target.Command(context.WithoutCancel(ctx), program, t.spec.Args...)
	var options []StartOption
	// A backend-issued application grant is scoped to one turn. Never
	// retain it in a server shared with a different run.
	if mux, ok := p.harness.(adapter.Multiplexer); ok && t.shared != nil && t.target.Container != nil && len(t.req.RuntimeEnv) == 0 && len(t.req.SecretEnv) == 0 && t.req.Overrides == nil {
		client, err := t.shared.servers.connect(command, mux)
		if err != nil {
			return err
		}
		defer client.Close()
		options = append(options, func(s *Session) { s.client = client })
	}
	session, err := Start(ctx, command, p.harness, t.run, events.update, options...)
	if err != nil {
		return err
	}
	if t.req.InteractionResponses != nil {
		go p.forwardAnswers(t, session)
	}
	outcome, runErr := session.Wait()
	events.abandoned(outcome.AbandonedJobs)
	if ctx.Err() != nil {
		if outcome.Result == adapter.ResultInterrupted && outcome.Last.Interrupted {
			// The CLI ended the stopped turn itself: report it, with what
			// it spent. A CLI killed before it did reports nothing.
			_ = events.finish(outcome, nil)
		}
		return nil
	}
	if failure, failed := session.Failure(); failed {
		runErr = p.readFailure(ctx, t, failure, outcome, runErr)
	}
	return events.finish(outcome, runErr)
}

// forwardAnswers hands the user's answers to t's interactions to session
// until the process exits. An answer the session refuses, such as one to a
// request the CLI already withdrew, is logged.
func (p *provider) forwardAnswers(t *turn, session *Session) {
	for {
		select {
		case <-session.Done():
			return
		case answer, ok := <-t.req.InteractionResponses:
			if !ok {
				return
			}
			if err := session.Send(adapter.Input{Kind: adapter.InputAnswer, Answer: answer}); err != nil {
				log.Printf("%s[%s] answer %s: %v", p.manifest.ID, t.req.ConversationID, answer.ID, err)
			}
		}
	}
}

// readFailure asks an adapter that implements adapter.FailureReader why t
// failed, on the machine t ran on. What it reads, joined with the
// Lifecycle's reason, replaces runErr; without an answer within
// failureReadTimeout, runErr stays.
func (p *provider) readFailure(ctx context.Context, t *turn, failure adapter.Failure, outcome adapter.Outcome, runErr error) error {
	reader, ok := p.harness.(adapter.FailureReader)
	if !ok || t.login.Machine == nil {
		return runErr
	}
	ctx, cancel := context.WithTimeout(ctx, failureReadTimeout)
	defer cancel()
	if read := reader.ReadFailure(ctx, failure, t.login); read != nil {
		return errors.Join(read, outcome.Err)
	}
	return runErr
}

// export runs t's context operation through the adapter's ContextExporter
// and reports what it produced: its plan-limit readings, even when it
// failed, then the native items and a completion with its usage.
func (p *provider) export(ctx context.Context, t *turn) error {
	exporter, ok := p.harness.(adapter.ContextExporter)
	if !ok {
		return service.ErrCompactionUnavailable
	}
	exported, err := exporter.ExportContext(ctx, t.req, t.login)
	stamp := func(event service.Event) service.Event {
		event.T, event.Provider, event.ConversationID = time.Now().UnixMilli(), p.manifest.ID, t.req.ConversationID
		return event
	}
	for _, quota := range exported.Quotas {
		t.emit(stamp(service.Event{Type: service.EventQuotaUpdated, Quota: &quota}))
	}
	if errors.Is(err, adapter.ErrNotSignedIn) || errors.Is(err, adapter.ErrRateLimited) {
		// A signed-out or rate-limited CLI cannot export now; the handoff
		// takes its next fallback, as for an exhausted quota.
		return fmt.Errorf("%w: %w", service.ErrCompactionUnavailable, err)
	}
	if err != nil {
		return err
	}
	t.emit(stamp(service.Event{Type: service.EventNativeContext, Data: exported.Items, SessionID: exported.SessionID}))
	completion := service.Event{Type: service.EventRunCompleted}
	if exported.Usage != nil {
		completion.Usage = exported.Usage.Raw()
	}
	t.emit(stamp(completion))
	return nil
}

// copyBack reconciles the login before releasing the account. A failed
// saved-account turn can rotate credentials too. Never copy an unvalidated
// failed default login over the canonical host files. A turn on a saved
// account copies its isolated home's login back from the project container
// and offers it to that account, which keeps it once the adapter validates
// it as the same account. A turn on the default login copies a refreshed
// login back from the project container to the host, and lets the account
// service capture the host login. Copies run one at a time; failures are
// logged.
func (p *provider) copyBack(t *turn) {
	// An access-only turn has no renewal to sync, even if the workspace
	// changed its credential file while the CLI was running.
	if t.grant.account != nil && t.grant.account.AccessOnly {
		return
	}
	// A file-based login may need validation after the pull. Keep the
	// staging files stable through both steps when several runs finish.
	if t.shared != nil {
		_ = t.shared.lock(context.Background())
		defer t.shared.unlock()
	}
	container := t.target.ContainerName()
	if t.home != nil {
		if container != "" && p.collector != nil {
			p.withTimeout(func(ctx context.Context) {
				if err := p.copyFromContainer(ctx, container, t.home.credentials); err != nil {
					log.Printf("%s[%s] copy the account login back from %s: %v", p.manifest.ID, t.req.ConversationID, container, err)
				}
			})
		}
		p.captureLogin(*t.grant.account, t.home.files, t.req.ConversationID)
		return
	}
	if container != "" && p.method.Credentials.Refreshed && p.collector != nil && !p.credentials.Empty() {
		p.withTimeout(func(ctx context.Context) {
			if err := p.copyFromContainer(ctx, container, p.credentials); err != nil {
				log.Printf("%s[%s] copy the login back from %s: %v", p.manifest.ID, t.req.ConversationID, container, err)
			}
		})
	}
	// A login copied back from a project container is untrusted: the account
	// service saves it only once it validates as the active account.
	if p.store != nil {
		p.withTimeout(func(ctx context.Context) {
			if err := p.store.accounts.CaptureAfterRun(ctx); err != nil {
				log.Printf("%s[%s] keep the account login after the run: %v", p.manifest.ID, t.req.ConversationID, err)
			}
		})
	}
}

// copyFromContainer copies the login credentials describe back from
// container to the host, one run at a time, so two runs ending together
// never mix their files.
func (p *provider) copyFromContainer(ctx context.Context, container string, credentials provisioning.CredentialSpec) error {
	p.writing.Lock()
	defer p.writing.Unlock()
	return p.collector.SyncFromContainer(ctx, container, credentials)
}

// withTimeout runs do with a fresh context bounded by the sync timeout, so
// a cancelled run still finishes its copy-back.
func (p *provider) withTimeout(do func(context.Context)) {
	ctx, cancel := context.WithTimeout(context.Background(), p.syncTimeout)
	defer cancel()
	do(ctx)
}

// machine returns the Machine of target running binary with the CLI home
// home, starting in workDir, which refuses the variables the platform owns.
func (p *provider) machine(target harnessruntime.Target, binary, home, workDir string) *Machine {
	machine := NewMachine(target, binary, home, workDir)
	machine.reserve(p.manifest, p.method)
	return machine
}

// containerPrefix returns the variables every container command in the CLI
// home home starts with: HOME, which is the user home holding an isolated
// home of a CLI found through HOME (Home.ViaHOME); the home variable,
// unless the CLI keeps files beside its home and home is the default one;
// and the sign-in method's credential variables.
func (p *provider) containerPrefix(home string, isolated bool) []string {
	prefix := []string{"HOME=" + containerUserHome}
	if p.manifest.Home.ViaHOME && isolated {
		prefix = []string{"HOME=" + userHomeOf(p.manifest, home, path.Dir)}
	}
	if p.manifest.Home.EnvVar != "" && (isolated || len(p.manifest.Home.Beside) == 0) {
		prefix = append(prefix, p.manifest.Home.EnvVar+"="+home)
	}
	// Stripped variables are not set here, not even empty: a container
	// command gets only the variables Remote passes, and the project's
	// secrets and runtime values with those names are already left out
	// (reservedVariables). An empty value is not an unset one: Claude Code
	// with an empty CLAUDE_SECURESTORAGE_CONFIG_DIR cannot read its login and
	// fails with "OAuth session expired and could not be refreshed".
	return append(prefix, p.method.Credentials.Env...)
}

// writeTempFiles creates dir, readable only by its owner, on target and
// writes files into it.
func writeTempFiles(ctx context.Context, target harnessruntime.Target, dir string, files []adapter.TempFile) error {
	if target.Container == nil {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		for _, file := range files {
			if err := os.WriteFile(filepath.Join(dir, file.Name), file.Content, 0o600); err != nil {
				return err
			}
		}
		return nil
	}
	if err := target.Command(ctx, "sh", "-c", `umask 077 && mkdir -p -- "$1"`, "mkdir-run", dir).Run(); err != nil {
		return fmt.Errorf("create run folder: %w", err)
	}
	for _, file := range files {
		write := target.Command(ctx, "sh", "-c", `umask 077 && cat > "$1"`, "write-run-file", filepath.Join(dir, file.Name))
		write.Stdin = strings.NewReader(string(file.Content))
		if err := write.Run(); err != nil {
			return fmt.Errorf("write run file %s: %w", file.Name, err)
		}
	}
	return nil
}

// randomSuffix returns 16 random hex characters for a run folder's name.
func randomSuffix() string {
	var buffer [8]byte
	_, _ = rand.Read(buffer[:])
	return hex.EncodeToString(buffer[:])
}

// removeTempDir removes the turn's temporary folder, if it has one, even
// when ctx was cancelled.
func (t *turn) removeTempDir(ctx context.Context) {
	if t.tempDir != "" {
		_ = t.target.RemovePrivateDir(ctx, t.tempDir)
	}
}

// updateAccess changes only the files whose projected contents changed.
// Merge with the live home's own settings. No workspace file is written
// back to the host or offered to the vault.
func (p *provider) updateAccess(ctx context.Context, t *turn, previous, next auth.RunCredential) error {
	ctx, cancel := context.WithTimeout(ctx, p.syncTimeout)
	defer cancel()
	before, err := p.store.keeper.WriteLogin(p.method.ID, nil, previous.Credential)
	if err != nil {
		return err
	}
	after, err := p.store.keeper.WriteLogin(p.method.ID, nil, next.Credential)
	if err != nil {
		return err
	}
	// Use a plain target for file reads so the running CLI's environment,
	// project secrets and startup scripts stay out of the transfer.
	container := t.target.ContainerName()
	home := t.home.host
	var target harnessruntime.Target
	if container != "" {
		home = t.home.container
		target.Container = &harnessruntime.ContainerCommandSpec{ContainerName: container}
	}
	machine := NewMachine(target, "", home, home)
	existing := map[string][]byte{}
	for name, data := range after {
		if bytes.Equal(before[name], data) {
			continue
		}
		if !filepath.IsLocal(name) || (t.home.files.paths[name] == "" && !t.home.files.inFolder(name)) {
			return adapter.ErrOutsideHome
		}
		if before[name] != nil {
			existing[name], err = machine.ReadFile(ctx, name, 0)
			if err != nil {
				return err
			}
		}
	}
	merged, err := p.store.keeper.WriteLogin(p.method.ID, existing, next.Credential)
	if err != nil {
		return err
	}
	for name, data := range after {
		if bytes.Equal(before[name], data) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if container == "" {
			if err := replacePrivateFile(t.home.files.path(name), merged[name]); err != nil {
				return err
			}
			continue
		}
		cmd := harnessruntime.BuildContainerCommand(ctx, harnessruntime.ContainerCommandSpec{
			ContainerName: container, Binary: "sh", Arguments: []string{"-c", replaceAccessScript, "replace-login", path.Join(t.home.container, name)},
		})
		cmd.Stdin = bytes.NewReader(merged[name])
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}
