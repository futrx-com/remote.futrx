package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/storage"
)

// fixedUploadTarget resolves every chat's uploads folder to dir, or fails
// with err.
type fixedUploadTarget struct {
	dir string
	err error
}

// Get is unused by the upload completion.
func (fixedUploadTarget) Get(context.Context, chat.ID) (chat.Meta, error) {
	return chat.Meta{}, chat.ErrNotFound
}

// UploadTarget returns dir or err.
func (f fixedUploadTarget) UploadTarget(context.Context, chat.ID) (string, error) {
	return f.dir, f.err
}

// completeUpload stages a finished upload in the upload folder and hands it
// to the service, as the tus completion consumer does.
func completeUpload(t *testing.T, uploads *storage.Uploads, chats service.Chats, id string, meta map[string]string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(uploads.Dir(), id), []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads.Dir(), id+".info"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := service.New(service.Config{}, storage.New(), uploads, service.Dependencies{Chats: chats})
	files.CompleteUpload(context.Background(), service.Upload{ID: id, Size: 7, Metadata: meta})
}

// newUploads returns an upload folder in a fresh data directory.
func newUploads(t *testing.T) *storage.Uploads {
	t.Helper()
	uploads, err := storage.NewUploads(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return uploads
}

func TestFinalizedUploadMovesIntoTheChatAndLeavesNothingBehind(t *testing.T) {
	uploads, target := newUploads(t), filepath.Join(t.TempDir(), ".uploads")

	completeUpload(t, uploads, fixedUploadTarget{dir: target}, "abc123", map[string]string{"chatId": "chat-1", "filename": "notes.txt"})

	if data, err := os.ReadFile(filepath.Join(target, "notes.txt")); err != nil || string(data) != "payload" {
		t.Fatalf("moved upload = %q, %v; want payload", data, err)
	}
	assertMissing(t, filepath.Join(uploads.Dir(), "abc123"))
	assertMissing(t, filepath.Join(uploads.Dir(), "abc123.info"))

	if info, err := os.Stat(filepath.Join(target, "notes.txt")); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("moved upload mode = %v, %v", info, err)
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() || info.Mode().Perm() != 0o755 {
		t.Fatalf("uploads folder = %v, %v", info, err)
	}
	if data, err := os.ReadFile(filepath.Join(target, ".gitignore")); err != nil || string(data) != "*\n" {
		t.Fatalf("uploads .gitignore = %q, %v", data, err)
	}
}

func TestFailedFinalizeDiscardsTheUploadsTempFiles(t *testing.T) {
	tests := []struct {
		name   string
		chats  fixedUploadTarget
		meta   map[string]string
		before func(t *testing.T, target string)
	}{
		{name: "missing chat id", meta: map[string]string{"filename": "notes.txt"}},
		{name: "blank chat id", meta: map[string]string{"chatId": "  ", "filename": "notes.txt"}},
		{name: "missing filename", meta: map[string]string{"chatId": "chat-1"}},
		{name: "invalid filename", meta: map[string]string{"chatId": "chat-1", "filename": ".."}},
		{name: "dot filename", meta: map[string]string{"chatId": "chat-1", "filename": "."}},
		{name: "chat cannot be resolved", chats: fixedUploadTarget{err: errors.New("chat not found")}, meta: map[string]string{"chatId": "chat-1", "filename": "notes.txt"}},
		{
			name: "destination exists",
			meta: map[string]string{"chatId": "chat-1", "filename": "notes.txt"},
			before: func(t *testing.T, target string) {
				if err := os.MkdirAll(target, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target, "notes.txt"), []byte("existing"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "uploads folder cannot be created",
			meta: map[string]string{"chatId": "chat-1", "filename": "notes.txt"},
			before: func(t *testing.T, target string) {
				if err := os.WriteFile(target, []byte("a file"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			uploads, target := newUploads(t), filepath.Join(t.TempDir(), ".uploads")
			chats := test.chats
			if chats.err == nil {
				chats.dir = target
			}
			if test.before != nil {
				test.before(t, target)
			}

			completeUpload(t, uploads, chats, "abc123", test.meta)

			assertMissing(t, filepath.Join(uploads.Dir(), "abc123"))
			assertMissing(t, filepath.Join(uploads.Dir(), "abc123.info"))
			if test.name == "destination exists" {
				if data, _ := os.ReadFile(filepath.Join(target, "notes.txt")); string(data) != "existing" {
					t.Fatalf("existing file = %q, want it untouched", data)
				}
			}
		})
	}
}

func TestFinalizedUploadKeepsOnlyTheBaseName(t *testing.T) {
	uploads, target := newUploads(t), filepath.Join(t.TempDir(), ".uploads")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, ".gitignore"), []byte("custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	completeUpload(t, uploads, fixedUploadTarget{dir: target}, "abc123", map[string]string{"chatId": " chat-1 ", "filename": " ../../etc/notes.txt "})

	if data, err := os.ReadFile(filepath.Join(target, "notes.txt")); err != nil || string(data) != "payload" {
		t.Fatalf("moved upload = %q, %v", data, err)
	}
	if data, _ := os.ReadFile(filepath.Join(target, ".gitignore")); string(data) != "custom\n" {
		t.Fatalf("existing .gitignore = %q, want it kept", data)
	}
}

func TestDiscardIgnoresIDsThatAreNotPlainNames(t *testing.T) {
	uploads := newUploads(t)
	outside := filepath.Join(filepath.Dir(uploads.Dir()), "keep-me")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })

	uploads.Discard("../keep-me")
	uploads.Discard("")

	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("discard reached outside tmpRoot: %v", err)
	}
}

func TestUploadsDiscard(t *testing.T) {
	uploads := newUploads(t)
	writeFiles(t, map[string]string{
		filepath.Join(uploads.Dir(), "abc"):       "chunks",
		filepath.Join(uploads.Dir(), "abc.info"):  "{}",
		filepath.Join(uploads.Dir(), "only.info"): "{}",
		// A folder with something in it cannot be removed; that is logged.
		filepath.Join(uploads.Dir(), "stuck", "inner"): "x",
	})

	uploads.Discard("abc")
	uploads.Discard("only")
	uploads.Discard("never-existed")
	uploads.Discard("stuck")

	assertMissing(t, filepath.Join(uploads.Dir(), "abc"))
	assertMissing(t, filepath.Join(uploads.Dir(), "abc.info"))
	assertMissing(t, filepath.Join(uploads.Dir(), "only.info"))
	if _, err := os.Stat(filepath.Join(uploads.Dir(), "stuck", "inner")); err != nil {
		t.Fatalf("stuck upload folder: %v", err)
	}
}

func TestUploadsMove(t *testing.T) {
	uploads := newUploads(t)
	if info, err := os.Stat(uploads.Dir()); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("upload folder = %v, %v", info, err)
	}
	target := filepath.Join(t.TempDir(), "chat", ".uploads")
	writeFiles(t, map[string]string{filepath.Join(uploads.Dir(), "abc"): "payload"})

	dest, err := uploads.Move("abc", target, "notes.txt")
	if err != nil || dest != filepath.Join(target, "notes.txt") {
		t.Fatalf("Move = %q, %v", dest, err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "payload" {
		t.Fatalf("moved = %q, %v", data, err)
	}

	if _, err := uploads.Move("abc", target, "notes.txt"); !errors.Is(err, workspacefiles.ErrUploadExists) ||
		err.Error() != "destination exists: "+dest {
		t.Fatalf("Move onto an existing file error = %v", err)
	}
	if _, err := uploads.Move("missing", target, "other.txt"); err == nil || !strings.HasPrefix(err.Error(), "move upload: ") {
		t.Fatalf("Move of a missing upload error = %v", err)
	}
	blocked := filepath.Join(t.TempDir(), "file")
	writeFiles(t, map[string]string{blocked: "x"})
	if _, err := uploads.Move("abc", filepath.Join(blocked, ".uploads"), "a.txt"); err == nil ||
		!strings.HasPrefix(err.Error(), "create uploads dir "+filepath.Join(blocked, ".uploads")+": ") {
		t.Fatalf("Move into an impossible folder error = %v", err)
	}

	// A .gitignore that cannot be written is logged and the upload still
	// moves.
	brokenTarget := filepath.Join(t.TempDir(), ".uploads")
	if err := os.MkdirAll(brokenTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(brokenTarget, "missing", "gitignore"), filepath.Join(brokenTarget, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, map[string]string{filepath.Join(uploads.Dir(), "def"): "second"})
	if dest, err := uploads.Move("def", brokenTarget, "second.txt"); err != nil {
		t.Fatalf("Move with a broken .gitignore = %q, %v", dest, err)
	}
}

func TestUploadsMoveAcrossFilesystems(t *testing.T) {
	other := "/dev/shm"
	if info, err := os.Stat(other); err != nil || !info.IsDir() {
		t.Skip("no second filesystem to copy across")
	}
	uploads := newUploads(t)
	target, err := os.MkdirTemp(other, "workspacefiles-")
	if err != nil {
		t.Skipf("cannot write to %s: %v", other, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(target) })
	writeFiles(t, map[string]string{
		filepath.Join(uploads.Dir(), "abc"):      "payload",
		filepath.Join(uploads.Dir(), "abc.info"): "{}",
	})

	dest, err := uploads.Move("abc", target, "notes.txt")
	if err != nil {
		t.Fatalf("Move across filesystems: %v", err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "payload" {
		t.Fatalf("copied = %q, %v", data, err)
	}
	assertMissing(t, filepath.Join(uploads.Dir(), "abc"))
	assertMissing(t, filepath.Join(uploads.Dir(), "abc.info"))
}

func TestNewUploadsFailsWhenTheFolderCannotBeCreated(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	writeFiles(t, map[string]string{dataDir: "not a folder"})
	if _, err := storage.NewUploads(dataDir); err == nil || !strings.HasPrefix(err.Error(), "create upload tmp: ") {
		t.Fatalf("NewUploads over a file error = %v", err)
	}
}

// chatUploads is a chat, inside a project or not, whose uploads folder is
// dir.
type chatUploads struct {
	meta chat.Meta
	dir  string
}

// Get returns the chat.
func (c chatUploads) Get(context.Context, chat.ID) (chat.Meta, error) { return c.meta, nil }

// UploadTarget returns dir.
func (c chatUploads) UploadTarget(context.Context, chat.ID) (string, error) { return c.dir, nil }

// A file saved for a chat lands in its uploads folder, beside a .gitignore,
// once: a name already there is kept, since files are named after their
// content. The agent of a project chat opens it under the container's
// /workspace; a chat outside a project at its host path.
func TestSaveChatFileLandsInTheChatsUploadsFolder(t *testing.T) {
	uploads := newUploads(t)
	dir := filepath.Join(t.TempDir(), "workspace", ".uploads")
	files := service.New(service.Config{}, storage.New(), uploads, service.Dependencies{Chats: chatUploads{meta: chat.Meta{ProjectID: "p1"}, dir: dir}})
	got, err := files.SaveChatFile(context.Background(), "chat-1", "handoff-ab.png", []byte("png bytes"))
	if err != nil || got != "/workspace/.uploads/handoff-ab.png" {
		t.Fatalf("SaveChatFile = %q, %v", got, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "handoff-ab.png")); err != nil || string(data) != "png bytes" {
		t.Fatalf("saved = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); err != nil {
		t.Fatalf("no .gitignore: %v", err)
	}
	if _, err := files.SaveChatFile(context.Background(), "chat-1", "handoff-ab.png", []byte("other")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "handoff-ab.png")); string(data) != "png bytes" {
		t.Fatalf("an existing file was overwritten: %q", data)
	}
	if _, err := files.SaveChatFile(context.Background(), "chat-1", "../escape.png", []byte("x")); err == nil {
		t.Fatal("a name outside the folder was accepted")
	}
	host := service.New(service.Config{}, storage.New(), uploads, service.Dependencies{Chats: chatUploads{dir: dir}})
	if got, err := host.SaveChatFile(context.Background(), "chat-2", "handoff-cd.png", []byte("x")); err != nil || got != filepath.Join(dir, "handoff-cd.png") {
		t.Fatalf("host chat SaveChatFile = %q, %v", got, err)
	}
}
