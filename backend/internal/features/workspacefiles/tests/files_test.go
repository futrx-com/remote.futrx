package tests

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
)

// TestSupportedMediaType checks which files open inline through OpenMedia: the
// legacy cases, then every supported extension in any case with its content
// type.
func TestSupportedMediaType(t *testing.T) {
	f := newFixture(t)
	files := f.service()
	tests := map[string]bool{
		"/workspace/screenshot.PNG": true,
		"/workspace/demo.mp4":       true,
		"/workspace/audio.m4a":      true,
		"/workspace/report.pdf":     true,
		"/workspace/app.tsx":        false,
		"/workspace/archive.zip":    false,
	}
	for path, want := range tests {
		t.Run(path, func(t *testing.T) {
			_, err := files.OpenMedia(f.hostWS, path)
			if got := !errors.Is(err, workspacefiles.ErrUnsupportedMedia); got != want {
				t.Fatalf("OpenMedia(%s) supported = %v (error %v), want %v", path, got, err, want)
			}
		})
	}

	for ext, contentType := range map[string]string{
		".aac": "audio/aac", ".avif": "image/avif", ".bmp": "image/bmp", ".flac": "audio/flac",
		".gif": "image/gif", ".ico": "image/x-icon", ".jpeg": "image/jpeg", ".jpg": "image/jpeg",
		".m4a": "audio/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".mp3": "audio/mpeg",
		".mp4": "video/mp4", ".oga": "audio/ogg", ".ogg": "audio/ogg", ".ogv": "video/ogg",
		".opus": "audio/opus", ".pdf": "application/pdf", ".png": "image/png", ".svg": "image/svg+xml",
		".tif": "image/tiff", ".tiff": "image/tiff", ".wav": "audio/wav", ".webm": "video/webm",
		".webp": "image/webp",
	} {
		for _, name := range []string{"media" + ext, "MEDIA" + strings.ToUpper(ext)} {
			writeFiles(t, map[string]string{filepath.Join(f.hostWS, name): "bytes"})
			media, err := files.OpenMedia(f.hostWS, "/workspace/"+name)
			if err != nil {
				t.Fatalf("OpenMedia(%s): %v", name, err)
			}
			if media.ContentType != contentType || media.File.Name != name {
				t.Fatalf("OpenMedia(%s) = %q %q, want %q", name, media.ContentType, media.File.Name, contentType)
			}
			_ = media.File.Close()
		}
	}
}

func TestOpenMedia(t *testing.T) {
	f := newFixture(t)
	files := f.service()
	modTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(f.hostWS, "photo.png"), modTime, modTime); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/workspace/photo.png", f.hostWS + "/photo.png", "/workspace/photo.png:3:1", " /workspace/photo.png#L2 "} {
		media, err := files.OpenMedia(f.hostWS, path)
		if err != nil {
			t.Fatalf("OpenMedia(%q): %v", path, err)
		}
		data, _ := io.ReadAll(media.File.Content())
		if string(data) != "\x89PNG-photo" || media.ContentType != "image/png" || media.File.Name != "photo.png" || !media.File.ModTime.Equal(modTime) {
			t.Fatalf("OpenMedia(%q) = %q %q %q %v", path, data, media.ContentType, media.File.Name, media.File.ModTime)
		}
		if err := media.File.Close(); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Symlink(filepath.Join(f.base, "projects", "secret.png"), filepath.Join(f.hostWS, "escape.png")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		cwd, path string
		want      error
	}{
		{f.hostWS, "/workspace/missing.png", workspacefiles.ErrFileNotFound},
		{f.hostWS, "/workspace/escape.png", workspacefiles.ErrFileNotFound},
		{f.hostWS, "/workspace/notes.txt", workspacefiles.ErrUnsupportedMedia},
		{f.hostWS, "/workspace/sub", workspacefiles.ErrUnsupportedMedia},
		{f.hostWS, "/workspace/../projects/secret.png", workspacefiles.ErrPathOutsideWorkspace},
		{f.hostWS, "", workspacefiles.ErrPathRequired},
		{f.hostWS, "photo.png", workspacefiles.ErrPathNotAbsolute},
		{"relative", "/workspace/photo.png", workspacefiles.ErrWorkspaceUnavailable},
		// A project chat works in src/, and media resolves from the
		// project's workspace root.
		{filepath.Join(f.projectWS, "src"), "/workspace/clip.mp4", nil},
	} {
		media, err := files.OpenMedia(tc.cwd, tc.path)
		if !errors.Is(err, tc.want) {
			t.Fatalf("OpenMedia(%q, %q) error = %v, want %v", tc.cwd, tc.path, err, tc.want)
		}
		if err == nil {
			_ = media.File.Close()
		}
	}
}

func TestOpenFile(t *testing.T) {
	f := newFixture(t)
	files := f.service()

	for _, tc := range []struct {
		cwd, path, name, content string
	}{
		{f.hostWS, "notes.txt", "notes.txt", "hello notes"},
		{f.hostWS, "/notes.txt", "notes.txt", "hello notes"},
		{f.hostWS, `  sub/keep.txt  `, "keep.txt", "kept"},
		{f.hostWS, "sub/../notes.txt", "notes.txt", "hello notes"},
		{filepath.Join(f.hostWS, "sub"), "notes.txt", "notes.txt", "hello notes"},
		{filepath.Join(f.projectWS, "src"), "src/app.go", "app.go", "package main"},
	} {
		file, err := files.OpenFile(tc.cwd, tc.path)
		if err != nil {
			t.Fatalf("OpenFile(%q, %q): %v", tc.cwd, tc.path, err)
		}
		data, _ := io.ReadAll(file.Content())
		if string(data) != tc.content || file.Name != tc.name || file.ModTime.IsZero() {
			t.Fatalf("OpenFile(%q, %q) = %q %q %v", tc.cwd, tc.path, data, file.Name, file.ModTime)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		cwd, path string
		want      error
	}{
		{f.hostWS, "", workspacefiles.ErrInvalidPath},
		{f.hostWS, "   ", workspacefiles.ErrInvalidPath},
		{f.hostWS, "/", workspacefiles.ErrInvalidPath},
		{f.hostWS, "..", workspacefiles.ErrInvalidPath},
		{"relative", "notes.txt", workspacefiles.ErrInvalidPath},
		{"", "notes.txt", workspacefiles.ErrInvalidPath},
		{f.hostWS, "../../secret.png", workspacefiles.ErrFileNotFound},
		{f.hostWS, "missing.txt", workspacefiles.ErrFileNotFound},
		{f.hostWS, "sub", workspacefiles.ErrFileNotFound},
	} {
		if _, err := files.OpenFile(tc.cwd, tc.path); !errors.Is(err, tc.want) {
			t.Fatalf("OpenFile(%q, %q) error = %v, want %v", tc.cwd, tc.path, err, tc.want)
		}
	}
}

func TestUploadSettings(t *testing.T) {
	f := newFixture(t)
	if got := f.service().UploadMaxBytes(); got != workspacefiles.DefaultUploadMaxBytes {
		t.Fatalf("default UploadMaxBytes = %d", got)
	}
	f.config = service.Config{UploadMaxBytes: 5}
	if got := f.service().UploadMaxBytes(); got != 5 {
		t.Fatalf("configured UploadMaxBytes = %d", got)
	}
	f.config = service.Config{UploadMaxBytes: -1}
	if got := f.service().UploadMaxBytes(); got != workspacefiles.DefaultUploadMaxBytes {
		t.Fatalf("negative UploadMaxBytes = %d", got)
	}
	if got := f.service().UploadDir(); got != f.uploads.Dir() || got != filepath.Join(f.base, "data", "uploads", "tmp") {
		t.Fatalf("UploadDir = %q", got)
	}

	for raw, want := range map[string]int64{
		"5": 5, " 7": 7, "10GB": 10, "1e3": 1, "0x10": 16, "12 34": 12,
		"": 0, "0": 0, "-3": 0, "lots": 0,
	} {
		if got := service.ParseUploadMaxBytes(raw); got != want {
			t.Fatalf("ParseUploadMaxBytes(%q) = %d, want %d", raw, got, want)
		}
	}
}
