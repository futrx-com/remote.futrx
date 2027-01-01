package tests

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// missingProjectContainers models a project directory after its project was
// deleted while an application instance record remained.
type missingProjectContainers struct{}

// ContainerName reports that the deleted project has no container name.
func (missingProjectContainers) ContainerName(context.Context, string) (string, error) {
	return "", project.ErrNotFound
}

// EnsureRunning reports that the deleted project cannot be started.
func (missingProjectContainers) EnsureRunning(context.Context, string) error {
	return project.ErrNotFound
}

// ListProjectIDs returns no projects after deletion.
func (missingProjectContainers) ListProjectIDs(context.Context) ([]string, error) {
	return nil, nil
}

// Run the actual installer and reconciliation scripts against a private
// filesystem tree. The fixtures have no service, proxy or external dependencies.
type managedRunner struct {
	*fakeRunner
	root string
}

func (r *managedRunner) Run(ctx context.Context, args ...string) (string, error) {
	if args[0] != "exec" {
		return r.fakeRunner.Run(ctx, args...)
	}
	return r.RunStdin(ctx, nil, args...)
}

// paths maps the container's folders to folders under root.
func (r *managedRunner) paths() *strings.Replacer {
	return strings.NewReplacer("/usr/local/lib/remote", r.root+"/receipts", "/usr/local/bin", r.root+"/bin", "/workspace/.agents", r.root+"/.agents",
		applications.FutrxAppReleaseRoot, r.root+"/releases", applications.FutrxAppDataRoot, r.root+"/data", applications.FutrxAppSecretsFile, r.root+"/workspace/.env",
		applications.ServiceUnitRoot, r.root+"/units", applications.WorkspaceIdleRoot, r.root+"/idle", applications.ServiceConfigRoot, r.root+"/config", "/proc/", r.root+"/proc/")
}

func (r *managedRunner) RunStdin(ctx context.Context, input io.Reader, args ...string) (string, error) {
	i := slices.Index(args, "--")
	if i < 0 || len(args) < i+3 || args[i+1] != "bash" {
		return "", fmt.Errorf("unexpected command %v", args)
	}
	paths := r.paths()
	argv := slices.Clone(args[i+2:])
	for j, arg := range argv {
		argv[j] = paths.Replace(arg)
	}
	cmd := exec.CommandContext(ctx, "bash", argv...)
	cmd.Dir = r.root
	cmd.Stdin = input
	if argv[0] == "-s" {
		script, err := io.ReadAll(input)
		if err != nil {
			return "", err
		}
		cmd.Stdin = strings.NewReader(paths.Replace(string(script)))
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestManagedCommandUpgrade(t *testing.T) {
	data := staticBackendFixture(t)
	r := &managedRunner{newFakeRunner("project"), t.TempDir()}
	if err := os.Mkdir(r.root+"/bin", 0755); err != nil {
		t.Fatal(err)
	}
	inst := applications.Instance{ApplicationID: "uploaded-app", Scope: applications.ScopeProject, ContainerName: "project"}
	release := func(command string, hook string) func() error {
		t.Helper()
		files := map[string]string{
			"application.json": strings.Replace(uploadedManifest, `"id":`, `"backend":{"access":"admin"},"id":`, 1),
			"bin/host":         string(data), "bin/container/" + command: string(data),
			"infra/install.sh": hook,
		}
		archive, err := io.ReadAll(zipOf(t, files))
		if err != nil {
			t.Fatal(err)
		}
		client := distributionFixture(t, archive, []string{command}, "install")
		catalog, _, _ := newTestRegistry(t)
		svc := svcMarketplaceService(catalog, &svcFakeStore{}, nil, catalog, client)
		if _, err := svcApply(t, svc, inst.ApplicationID, "1.0.0"); err != nil {
			t.Fatal(err)
		}
		app, _ := catalog.Get(inst.ApplicationID)
		installer := containerinstall.New(r, catalog, nil)
		return func() error {
			err := installer.Install(t.Context(), service.InstallSpec{Application: app, Instance: inst})
			if err == nil {
				inst.ContainerBuildVersion = app.Container.BuildVersion
			}
			return err
		}
	}
	if err := release("first", "true")(); err != nil {
		t.Fatal(err)
	}
	first := r.root + "/bin/first"
	if err := release("second", "exit 42")(); err == nil {
		t.Fatal("failed hook accepted")
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("pruned before success: %v", err)
	}
	retry := release("second", "true")
	if err := retry(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("obsolete command survived retry")
	}
	last := r.root + "/bin/second"
	if err := os.Rename(last, last+".saved"); err != nil {
		t.Fatal(err)
	}
	writeBinaryFixture(t, r.root+"/bin", "second", data)
	drop := func() error {
		return containerinstall.New(r, nil, nil).Install(t.Context(), service.InstallSpec{Instance: inst, Application: service.Application{ID: inst.ApplicationID, Version: "3"}})
	}
	if err := drop(); err == nil || !strings.Contains(err.Error(), last) {
		t.Fatalf("same bytes, different inode: %v", err)
	}
	if err := os.Rename(last+".saved", last); err != nil {
		t.Fatal(err)
	}
	if err := drop(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{last, r.root + "/receipts/uploaded-app.commands", r.root + "/receipts/uploaded-app.build"} {
		if _, err := os.Lstat(name); !os.IsNotExist(err) {
			t.Fatalf("left behind %s: %v", name, err)
		}
	}
}

func TestManagedSkillUpgrade(t *testing.T) {
	r := &managedRunner{newFakeRunner("project"), t.TempDir()}
	inst := applications.Instance{ApplicationID: "kit", Scope: applications.ScopeProject, ContainerName: "project"}
	release := func(name, body string) error {
		t.Helper()
		files := map[string]string{}
		if name != "" {
			files["applications/kit/skills/"+name+"/SKILL.md"] = body
		}
		catalog, err := skillCatalog(files)
		if err != nil {
			t.Fatal(err)
		}
		app, _ := catalog.Get("kit")
		app.Install, app.Service = "", nil
		err = containerinstall.New(r, catalog, nil).Install(t.Context(), service.InstallSpec{Application: app, Instance: inst})
		if err == nil {
			inst.ManagedSkills = name != ""
		}
		return err
	}
	if err := release("demo", "first"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(r.root, ".agents", "skills", "demo")
	skill := dir + "/SKILL.md"
	writeBinaryFixture(t, dir, "notes", []byte("mine"))
	if err := release("demo", "second"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(skill); err != nil || string(got) != "second" {
		t.Fatalf("updated skill: %q %v", got, err)
	}
	writeBinaryFixture(t, dir, "SKILL.md", []byte("edited"))
	for _, name := range []string{"demo", "renamed", ""} {
		if err := release(name, "third"); err == nil || !strings.Contains(err.Error(), skill) {
			t.Fatalf("missing conflict for %q: %v", name, err)
		}
		if got, err := os.ReadFile(skill); err != nil || string(got) != "edited" {
			t.Fatalf("edited skill: %q %v", got, err)
		}
	}
	if err := os.Rename(skill, skill+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := release("renamed", "third"); err != nil {
		t.Fatal(err)
	}
	if err := release("", ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{dir + "/.skill.sha256", filepath.Dir(dir) + "/renamed", r.root + "/.agents/.remote-kit.skills"} {
		if _, err := os.Lstat(name); !os.IsNotExist(err) {
			t.Fatalf("left behind %s: %v", name, err)
		}
	}
	for _, name := range []string{dir + "/notes", skill + ".saved"} {
		if _, err := os.Stat(name); err != nil {
			t.Fatalf("lost neighbor: %v", err)
		}
	}
	if err := os.Symlink(dir+"/notes", skill); err != nil {
		t.Fatal(err)
	}
	if err := release("demo", "fourth"); err == nil || !strings.Contains(err.Error(), skill) {
		t.Fatalf("accepted symlink: %v", err)
	}
}

func TestStoppedProjectRetiresLastManagedFilesOnStart(t *testing.T) {
	for _, skill := range []bool{false, true} {
		inst := svcInstalledAt("copy", "p1", "1", applications.StatusStopped)
		if skill {
			inst.ManagedSkills = true
		} else {
			inst.ContainerBuildVersion = "old"
		}
		store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {inst}}}
		installer := &svcRecordingInstaller{}
		svc := svcUpgradeService(store, service.Application{ID: "db", Version: "3"}, installer)
		if got := svc.UpgradeProject(t.Context(), "p1"); len(got) != 0 {
			t.Fatalf("upgraded stopped copy: %+v", got)
		}
		if _, err := svc.Start(t.Context(), inst.ID); err != nil {
			t.Fatal(err)
		}
		saved, ok, err := store.Get(t.Context(), inst.ID)
		if err != nil || !ok || len(installer.installed) != 1 || saved.ApplicationVersion != "3" || saved.ManagedSkills || saved.ContainerBuildVersion != "" {
			t.Fatalf("failed to retire old inventory: %+v %v", saved, err)
		}
	}
}

// TestUpgradePrunesOrphanedProjectApplication verifies an upgrade pass drops
// an instance whose owning project no longer exists.
func TestUpgradePrunesOrphanedProjectApplication(t *testing.T) {
	inst := svcInstalledAt("orphan", "deleted-project", "1", applications.StatusRunning)
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"deleted-project": {inst}}}
	catalog, _, _ := newTestRegistry(t)
	svc := service.New(catalog, store, &svcRecordingInstaller{}, missingProjectContainers{}, nil)

	if got := svc.UpgradeProject(t.Context(), "deleted-project"); len(got) != 0 {
		t.Fatalf("orphan upgrade outcomes = %+v, want none", got)
	}
	if _, found, err := store.Get(t.Context(), inst.ID); err != nil || found {
		t.Fatalf("orphan still stored: found %v, error %v", found, err)
	}
}

func TestUpgradeAddsProjectSkillToHostOnlyApp(t *testing.T) {
	inst := svcInstalledAt("copy", "p1", "1", applications.StatusRunning)
	inst.ContainerName = ""
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {inst}}}
	installer := &svcRecordingInstaller{}
	svc := svcUpgradeService(store, service.Application{ID: "db", Version: "2", Skills: []string{"demo"}}, installer)
	if got := svc.UpgradeProject(t.Context(), "p1"); len(got) != 1 || got[0].Error != "" {
		t.Fatalf("upgrade: %+v", got)
	}
	saved, ok, err := store.Get(t.Context(), inst.ID)
	if err != nil || !ok || !saved.ManagedSkills || saved.ContainerName != "project-container" || len(installer.installed) != 1 {
		t.Fatalf("project target: %+v %v", saved, err)
	}
}

func TestManagedSkillUninstallDeletesEditsAndPreservesLegacyFiles(t *testing.T) {
	r := &managedRunner{newFakeRunner("project"), t.TempDir()}
	catalog, err := skillCatalog(map[string]string{"applications/kit/skills/demo/SKILL.md": "first"})
	if err != nil {
		t.Fatal(err)
	}
	installer := containerinstall.New(r, catalog, nil)
	spec := service.InstallSpec{
		Application: service.Application{ID: "kit", Skills: []string{"demo"}},
		Instance:    applications.Instance{ApplicationID: "kit", Scope: applications.ScopeProject, ContainerName: "project", ManagedSkills: true},
	}
	if err := installer.Install(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(r.root, ".agents", "skills", "demo")
	writeBinaryFixture(t, dir, "SKILL.md", []byte("mine"))
	writeBinaryFixture(t, dir, "notes", []byte("separate"))
	retry := spec
	retry.RetryCleanup = true
	if err := installer.Uninstall(t.Context(), retry); err == nil || !strings.Contains(err.Error(), dir+"/SKILL.md") {
		t.Fatalf("retry ignored local edits: %v", err)
	}
	if got, err := os.ReadFile(dir + "/SKILL.md"); err != nil || string(got) != "mine" {
		t.Fatalf("retry changed skill: %q %v", got, err)
	}
	writeBinaryFixture(t, dir, ".skill.sha256", []byte("edited marker"))
	if err := installer.Uninstall(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{dir + "/SKILL.md", dir + "/.skill.sha256", r.root + "/.agents/.remote-kit.skills"} {
		if _, err := os.Lstat(file); !os.IsNotExist(err) {
			t.Fatalf("left behind %s: %v", file, err)
		}
	}
	if got, err := os.ReadFile(dir + "/notes"); err != nil || string(got) != "separate" {
		t.Fatalf("lost other files: %q %v", got, err)
	}
	writeBinaryFixture(t, dir, "SKILL.md", []byte("mine"))
	// A matching legacy sidecar alone does not establish which app owns the file.
	writeBinaryFixture(t, dir, ".skill.sha256", []byte(binaryDigest([]byte("mine"))))
	if err := installer.Install(t.Context(), spec); err == nil || !strings.Contains(err.Error(), dir+"/SKILL.md") {
		t.Fatalf("claimed legacy file: %v", err)
	}
	if err := installer.Uninstall(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dir + "/SKILL.md"); err != nil || string(got) != "mine" {
		t.Fatalf("edited skill: %q %v", got, err)
	}
}

func TestUninstallAfterUpgradeDropsLastCommand(t *testing.T) {
	r := &managedRunner{newFakeRunner("project"), t.TempDir()}
	catalog, err := skillCatalog(nil)
	if err != nil {
		t.Fatal(err)
	}
	installer := containerinstall.New(r, catalog, nil)
	spec := service.InstallSpec{Application: service.Application{ID: "kit"}, Instance: applications.Instance{Scope: applications.ScopeProject, ContainerName: "project", ApplicationID: "kit", ContainerBuildVersion: "old"}}
	owned := r.root + "/receipts/kit.commands"
	other := r.root + "/receipts/other.commands"
	bin := r.root + "/bin"
	for _, dir := range []string{owned, other, bin} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"edited", "link", "shared", "missing"} {
		writeBinaryFixture(t, owned, name, []byte("old identity"))
	}
	writeBinaryFixture(t, other, "shared", []byte("other app"))
	for _, name := range []string{"edited", "shared", "unrelated"} {
		writeBinaryFixture(t, bin, name, []byte("new bytes"))
	}
	if err := os.Symlink(bin+"/unrelated", bin+"/link"); err != nil {
		t.Fatal(err)
	}
	if err := installer.Uninstall(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{bin + "/edited", bin + "/link", owned} {
		if _, err := os.Lstat(file); !os.IsNotExist(err) {
			t.Fatalf("left behind %s: %v", file, err)
		}
	}
	for _, file := range []string{bin + "/unrelated", bin + "/shared", other + "/shared"} {
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("lost %s: %v", file, err)
		}
	}
}
