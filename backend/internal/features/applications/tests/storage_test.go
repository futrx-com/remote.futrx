package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func svcNewStorage(t *testing.T) (*storage.Store, string) {
	t.Helper()
	dataDir := t.TempDir()
	store, err := storage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	return store, filepath.Join(dataDir, applications.StoreDir)
}

func svcPut(t *testing.T, store *storage.Store, inst service.Instance) {
	t.Helper()
	if err := store.Put(context.Background(), inst); err != nil {
		t.Fatal(err)
	}
}

func svcGlobalInstance(id string) service.Instance {
	return service.Instance{ID: id, ApplicationID: "db", Scope: applications.ScopeGlobal}
}

func svcProjectInstance(id, projectID string) service.Instance {
	return service.Instance{ID: id, ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: projectID}
}

// An instance is addressed by id alone — start, stop and uninstall all begin
// with one — so a lookup has to find it whichever file holds it, and has to say
// so when nothing does.
func TestGetFindsAnInstanceInAnyScope(t *testing.T) {
	store, root := svcNewStorage(t)
	svcPut(t, store, svcGlobalInstance("g1"))
	svcPut(t, store, svcProjectInstance("p1a", "alpha"))
	svcPut(t, store, svcProjectInstance("p1b", "beta"))

	for id, wantProject := range map[string]string{"g1": "", "p1a": "alpha", "p1b": "beta"} {
		inst, ok, err := store.Get(context.Background(), id)
		if err != nil || !ok {
			t.Fatalf("get %s: ok = %v, err = %v", id, ok, err)
		}
		if inst.ProjectID != wantProject {
			t.Errorf("get %s: project = %q, want %q", id, inst.ProjectID, wantProject)
		}
	}
	// Repeated lookups go through the index; they must still answer the same.
	if _, ok, _ := store.Get(context.Background(), "p1b"); !ok {
		t.Error("a second lookup of the same instance missed it")
	}
	if _, ok, err := store.Get(context.Background(), "nope"); ok || err != nil {
		t.Errorf("get of an unknown id: ok = %v, err = %v", ok, err)
	}
	// A fresh store over the same directory has no index yet, and still finds
	// what is on disk.
	reopened, err := storage.New(filepath.Dir(root))
	if err != nil {
		t.Fatal(err)
	}
	if inst, ok, err := reopened.Get(context.Background(), "p1b"); !ok || err != nil || inst.ProjectID != "beta" {
		t.Errorf("a reopened store missed p1b: %+v %v %v", inst, ok, err)
	}
}

// Deleting is what uninstall ends with. It has to remove the instance from the
// file that actually holds it and leave every other instance alone.
func TestDeleteRemovesOnlyTheNamedInstance(t *testing.T) {
	store, _ := svcNewStorage(t)
	svcPut(t, store, svcGlobalInstance("g1"))
	svcPut(t, store, svcProjectInstance("p1a", "alpha"))
	svcPut(t, store, svcProjectInstance("p1b", "beta"))

	if err := store.Delete(context.Background(), "p1a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Get(context.Background(), "p1a"); ok {
		t.Error("the deleted instance is still readable")
	}
	// Deleting an id that is gone is not an error: uninstall retries.
	if err := store.Delete(context.Background(), "p1a"); err != nil {
		t.Fatalf("second delete: %v", err)
	}

	all, err := store.ListAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("ListAll returned %d instances, want the 2 survivors: %+v", len(all), all)
	}
}

// Each scope has its own file, lists come back oldest first, and records are
// written privately because they may carry generated secrets.
func TestStorageListsEachScopeFromItsOwnFile(t *testing.T) {
	store, root := svcNewStorage(t)
	ctx := context.Background()
	newer := svcGlobalInstance("g2")
	newer.CreatedAt = 20
	older := svcGlobalInstance("g1")
	older.CreatedAt = 10
	svcPut(t, store, newer)
	svcPut(t, store, older)
	svcPut(t, store, svcProjectInstance("p1", "alpha"))
	// A project instance without a project belongs with the global ones.
	orphan := svcProjectInstance("orphan", "")
	orphan.CreatedAt = 30
	svcPut(t, store, orphan)

	globals, err := store.ListGlobal(ctx)
	if err != nil || len(globals) != 3 || globals[0].ID != "g1" || globals[1].ID != "g2" || globals[2].ID != "orphan" {
		t.Fatalf("globals = %+v, %v", globals, err)
	}
	alpha, err := store.ListProject(ctx, "alpha")
	if err != nil || len(alpha) != 1 || alpha[0].ID != "p1" {
		t.Fatalf("alpha = %+v, %v", alpha, err)
	}
	if empty, err := store.ListProject(ctx, "nobody"); err != nil || len(empty) != 0 {
		t.Fatalf("an unknown project = %+v, %v", empty, err)
	}

	for _, path := range []string{
		filepath.Join(root, applications.StoreGlobalFile),
		filepath.Join(root, applications.StoreProjectsDir, "alpha.json"),
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %v, want 0600", path, info.Mode().Perm())
		}
	}
	// Files that are not project records are ignored by the full listing.
	if err := os.Mkdir(filepath.Join(root, applications.StoreProjectsDir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, applications.StoreProjectsDir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, applications.StoreProjectsDir, "empty.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := store.ListAll(ctx)
	if err != nil || len(all) != 4 {
		t.Fatalf("all = %+v, %v", all, err)
	}
}

// The index is a hint: an instance moved by another writer is still found
// where it actually is, and deleted from there.
func TestStorageIndexIsOnlyAHint(t *testing.T) {
	store, root := svcNewStorage(t)
	ctx := context.Background()
	svcPut(t, store, svcProjectInstance("moving", "alpha"))
	if _, ok, err := store.Get(ctx, "moving"); !ok || err != nil {
		t.Fatalf("get: %v %v", ok, err)
	}
	// Another process moves the record to a different project file.
	alpha := filepath.Join(root, applications.StoreProjectsDir, "alpha.json")
	raw, err := os.ReadFile(alpha)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, applications.StoreProjectsDir, "beta.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(alpha, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Get(ctx, "moving"); !ok || err != nil {
		t.Fatalf("a stale hint hid the moved record: %v %v", ok, err)
	}

	// The record moves back; the hint now points at beta, and delete must
	// still remove it from alpha.
	if err := os.WriteFile(alpha, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, applications.StoreProjectsDir, "beta.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, "moving"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Get(ctx, "moving"); ok || err != nil {
		t.Fatalf("deleted record still found: %v %v", ok, err)
	}
}

func TestStorageReportsUnreadableRecords(t *testing.T) {
	ctx := context.Background()

	if _, err := storage.New(filepath.Join(t.TempDir(), "file")); err != nil {
		t.Fatalf("a new data dir must be created: %v", err)
	}
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.New(blocked); err == nil {
		t.Fatal("a data dir that is a file was accepted")
	}

	store, root := svcNewStorage(t)
	svcPut(t, store, svcGlobalInstance("g1"))
	if err := os.WriteFile(filepath.Join(root, applications.StoreGlobalFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ListGlobal(ctx); err == nil {
		t.Fatal("corrupt global file listed")
	}
	if _, err := store.ListAll(ctx); err == nil {
		t.Fatal("corrupt global file listed by ListAll")
	}
	if _, _, err := store.Get(ctx, "g1"); err == nil {
		t.Fatal("corrupt hinted file read")
	}
	if _, _, err := store.Get(ctx, "unhinted"); err == nil {
		t.Fatal("corrupt file skipped by the full scan")
	}
	if err := store.Put(ctx, svcGlobalInstance("g2")); err == nil {
		t.Fatal("write over a corrupt file accepted")
	}
	if err := store.Delete(ctx, "g1"); err == nil {
		t.Fatal("delete from a corrupt file accepted")
	}

	project := filepath.Join(root, applications.StoreProjectsDir, "alpha.json")
	if err := os.WriteFile(project, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ListProject(ctx, "alpha"); err == nil {
		t.Fatal("corrupt project file listed")
	}

	// A projects folder that cannot be read fails the scans that need it.
	if err := os.RemoveAll(filepath.Join(root, applications.StoreProjectsDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, applications.StoreProjectsDir), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, applications.StoreGlobalFile), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ListAll(ctx); err == nil {
		t.Fatal("an unreadable projects folder was listed")
	}
	if _, _, err := store.Get(ctx, "unhinted"); err == nil {
		t.Fatal("an unreadable projects folder was scanned")
	}
	if err := store.Delete(ctx, "g1"); err == nil {
		t.Fatal("an unreadable projects folder was searched")
	}
	if err := store.Put(ctx, svcProjectInstance("p", "alpha")); err == nil {
		t.Fatal("a project record was written under a file")
	}

	// Without a projects folder at all there are only global records.
	if err := os.Remove(filepath.Join(root, applications.StoreProjectsDir)); err != nil {
		t.Fatal(err)
	}
	svcPut(t, store, svcGlobalInstance("g3"))
	all, err := store.ListAll(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("globals without a projects folder = %+v, %v", all, err)
	}
	if _, ok, err := store.Get(ctx, "nope"); ok || err != nil {
		t.Fatalf("lookup without a projects folder = %v, %v", ok, err)
	}
	if err := store.Delete(ctx, "g3"); err != nil {
		t.Fatalf("delete without a projects folder = %v", err)
	}

	// A global file that is a directory cannot be read.
	if err := os.Remove(filepath.Join(root, applications.StoreGlobalFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, applications.StoreGlobalFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ListGlobal(ctx); err == nil {
		t.Fatal("a directory was read as the global file")
	}
}

// Turn receipts are kept per installed copy under hashed names, survive a new
// store over the same directory, and go with the copy.
func TestTurnStoreKeepsReceiptsPerInstallation(t *testing.T) {
	dataDir := t.TempDir()
	turns := storage.NewTurnStore(dataDir)
	ctx := context.Background()
	record := service.AgentTurnRecord{
		Request: api.AgentTurnRequest{RequestID: "../../escape", ChatID: "chat", Prompt: "Do it"},
		Turn:    api.AgentTurn{RequestID: "../../escape", Status: "running"},
	}

	if _, found, err := turns.Get(ctx, "copy", "../../escape"); found || err != nil {
		t.Fatalf("receipt before put: %v %v", found, err)
	}
	if err := turns.Put(ctx, "copy", record); err != nil {
		t.Fatal(err)
	}
	reopened := storage.NewTurnStore(dataDir)
	got, found, err := reopened.Get(ctx, "copy", "../../escape")
	if err != nil || !found || got.Turn.Status != "running" || got.Request.Prompt != "Do it" {
		t.Fatalf("receipt = %+v %v %v", got, found, err)
	}
	if _, found, _ := reopened.Get(ctx, "other-copy", "../../escape"); found {
		t.Fatal("a receipt leaked to another installation")
	}
	err = filepath.WalkDir(filepath.Join(dataDir, applications.TurnsDir), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if filepath.Base(path) == "escape" {
			t.Errorf("a request id became a path: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := turns.Delete(ctx, "copy", "../../escape"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := turns.Get(ctx, "copy", "../../escape"); found {
		t.Fatal("deleted receipt still found")
	}
	if err := turns.Delete(ctx, "copy", "../../escape"); err != nil {
		t.Fatalf("deleting a missing receipt = %v", err)
	}

	if err := turns.Put(ctx, "copy", record); err != nil {
		t.Fatal(err)
	}
	if err := turns.Remove(ctx, "copy"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := turns.Get(ctx, "copy", "../../escape"); found {
		t.Fatal("removed installation kept its receipts")
	}
	if err := storage.NewTurnStore(t.TempDir()).Remove(ctx, "never"); err != nil {
		t.Fatalf("removing from an empty store = %v", err)
	}
}

func TestTurnStoreRefusesCancelledAndCorruptWork(t *testing.T) {
	dataDir := t.TempDir()
	turns := storage.NewTurnStore(dataDir)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	record := service.AgentTurnRecord{Request: api.AgentTurnRequest{RequestID: "job"}}
	if _, _, err := turns.Get(cancelled, "copy", "job"); !errors.Is(err, context.Canceled) {
		t.Errorf("get = %v", err)
	}
	if err := turns.Put(cancelled, "copy", record); !errors.Is(err, context.Canceled) {
		t.Errorf("put = %v", err)
	}
	if err := turns.Delete(cancelled, "copy", "job"); !errors.Is(err, context.Canceled) {
		t.Errorf("delete = %v", err)
	}
	if err := turns.Remove(cancelled, "copy"); !errors.Is(err, context.Canceled) {
		t.Errorf("remove = %v", err)
	}

	ctx := context.Background()
	if err := turns.Put(ctx, "copy", record); err != nil {
		t.Fatal(err)
	}
	var file string
	_ = filepath.WalkDir(filepath.Join(dataDir, applications.TurnsDir), func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			file = path
		}
		return err
	})
	if err := os.WriteFile(file, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	var syntax *json.SyntaxError
	if _, found, err := turns.Get(ctx, "copy", "job"); found || !errors.As(err, &syntax) {
		t.Fatalf("corrupt receipt = %v %v", found, err)
	}
	// A receipt name that is a directory can be neither read nor deleted.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(file, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := turns.Get(ctx, "copy", "job"); err == nil {
		t.Fatal("a directory was read as a receipt")
	}
	if err := turns.Delete(ctx, "copy", "job"); err == nil {
		t.Fatal("a directory was deleted as a receipt")
	}
	if err := turns.Put(ctx, "copy", record); err == nil {
		t.Fatal("a receipt replaced a directory")
	}

	// A data directory that is a file cannot hold receipts.
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storage.NewTurnStore(blocked).Put(ctx, "copy", record); err == nil {
		t.Fatal("a receipt was written under a file")
	}
}
