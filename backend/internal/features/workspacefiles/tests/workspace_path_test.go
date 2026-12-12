package tests

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
)

func TestResolveFile(t *testing.T) {
	workspaceRoot := "/var/lib/remote/projects/graphixy-ai/workspace"
	tests := []struct {
		name       string
		rawPath    string
		cwd        string
		wantFile   string
		wantRoot   string
		wantLine   int
		wantColumn int
	}{
		{name: "container workspace file", rawPath: "/workspace/app-graphixy-full-page-4k.png", cwd: workspaceRoot, wantFile: workspaceRoot + "/app-graphixy-full-page-4k.png", wantRoot: workspaceRoot},
		{name: "container workspace from nested cwd", rawPath: "/workspace/src/App.tsx", cwd: workspaceRoot + "/src/components", wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot},
		{name: "container workspace file with line", rawPath: "/workspace/src/App.tsx:87", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot, wantLine: 87},
		{name: "container workspace file with line and column", rawPath: "/workspace/src/App.tsx:87:5", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot, wantLine: 87, wantColumn: 5},
		{name: "host workspace file", rawPath: workspaceRoot + "/assets/logo.png", cwd: workspaceRoot, wantFile: workspaceRoot + "/assets/logo.png", wantRoot: workspaceRoot},
		{name: "workspace root", rawPath: "/workspace", cwd: workspaceRoot, wantFile: workspaceRoot, wantRoot: workspaceRoot},
		// Line references in a fragment, and query strings, which the
		// legacy suite did not cover.
		{name: "fragment line", rawPath: "/workspace/src/App.tsx#L12", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot, wantLine: 12},
		{name: "fragment line and column", rawPath: "/workspace/src/App.tsx#12:4", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot, wantLine: 12, wantColumn: 4},
		{name: "fragment line with bad column", rawPath: "/workspace/src/App.tsx#L12:x", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot, wantLine: 12},
		{name: "query before fragment", rawPath: "/workspace/src/App.tsx?raw=1#L3", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot, wantLine: 3},
		{name: "fragment that is not a line", rawPath: "/workspace/src/App.tsx#intro", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot},
		{name: "empty fragment", rawPath: "/workspace/src/App.tsx#", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot},
		{name: "zero line fragment", rawPath: "/workspace/src/App.tsx#L0", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot},
		{name: "query", rawPath: "/workspace/src/App.tsx?raw=1", cwd: workspaceRoot, wantFile: workspaceRoot + "/src/App.tsx", wantRoot: workspaceRoot},
		{name: "colon that is not a line", rawPath: "/workspace/notes:draft.md", cwd: workspaceRoot, wantFile: workspaceRoot + "/notes:draft.md", wantRoot: workspaceRoot},
		{name: "column that is not a line", rawPath: "/workspace/a:b:7", cwd: workspaceRoot, wantFile: workspaceRoot + "/a:b", wantRoot: workspaceRoot, wantLine: 7},
		{name: "cwd is the container workspace", rawPath: "/workspace/a.png", cwd: "/workspace", wantFile: "/workspace/a.png", wantRoot: "/workspace"},
		{name: "cwd outside any workspace folder", rawPath: "/srv/app/a.png", cwd: "/srv/app", wantFile: "/srv/app/a.png", wantRoot: "/srv/app"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := service.ResolveFile(test.rawPath, test.cwd)
			if err != nil {
				t.Fatalf("ResolveFile() error = %v", err)
			}
			if got.FilePath != test.wantFile || got.WorkspaceRoot != test.wantRoot || got.Line != test.wantLine || got.Column != test.wantColumn {
				t.Fatalf("ResolveFile() = %#v", got)
			}
		})
	}
}

func TestResolveFileRejectsUnsafePaths(t *testing.T) {
	workspaceRoot := "/var/lib/remote/projects/graphixy-ai/workspace"
	for _, rawPath := range []string{"", "relative/file.txt", "/workspace/../etc/passwd", "/var/lib/remote/projects/graphixy-ai/secret.txt", "/etc/passwd"} {
		t.Run(rawPath, func(t *testing.T) {
			if got, err := service.ResolveFile(rawPath, workspaceRoot); err == nil {
				t.Fatalf("ResolveFile() = (%#v, nil), want error", got)
			}
		})
	}
}

func TestResolveFileErrors(t *testing.T) {
	workspaceRoot := "/var/lib/remote/projects/graphixy-ai/workspace"
	for _, tc := range []struct {
		rawPath, cwd string
		want         error
	}{
		{"/workspace/a.png", "relative/cwd", workspacefiles.ErrWorkspaceUnavailable},
		{"/workspace/a.png", "", workspacefiles.ErrWorkspaceUnavailable},
		{"   ", workspaceRoot, workspacefiles.ErrPathRequired},
		{":12", workspaceRoot, workspacefiles.ErrPathRequired},
		{"relative/file.txt", workspaceRoot, workspacefiles.ErrPathNotAbsolute},
		{"/workspace/../etc/passwd", workspaceRoot, workspacefiles.ErrPathOutsideWorkspace},
		{"/etc/passwd", workspaceRoot, workspacefiles.ErrPathOutsideWorkspace},
		{workspaceRoot + "/../secret.txt", workspaceRoot, workspacefiles.ErrPathOutsideWorkspace},
	} {
		if _, err := service.ResolveFile(tc.rawPath, tc.cwd); !errors.Is(err, tc.want) {
			t.Fatalf("ResolveFile(%q, %q) error = %v, want %v", tc.rawPath, tc.cwd, err, tc.want)
		}
	}
}

func TestWorkspaceRoot(t *testing.T) {
	for cwd, want := range map[string]string{
		"/var/lib/remote/projects/p/workspace":       "/var/lib/remote/projects/p/workspace",
		"/var/lib/remote/projects/p/workspace/":      "/var/lib/remote/projects/p/workspace",
		"/var/lib/remote/projects/p/workspace/src/a": "/var/lib/remote/projects/p/workspace",
		" /var/lib/remote/projects/p/workspace/src ": "/var/lib/remote/projects/p/workspace",
		"/workspace":              "/workspace",
		"/workspace/src":          "/workspace",
		"/home/user/project":      "/home/user/project",
		"/home/user/workspaces/a": "/home/user/workspaces/a",
		"relative/workspace":      "",
		"":                        "",
	} {
		if got := service.WorkspaceRoot(cwd); got != want {
			t.Fatalf("WorkspaceRoot(%q) = %q, want %q", cwd, got, want)
		}
	}
}

func TestContains(t *testing.T) {
	for _, tc := range []struct {
		path, root string
		want       bool
	}{
		{"/w", "/w", true},
		{"/w/a/b", "/w", true},
		{"/w/..a", "/w", true},
		{"/", "/w", false},
		{"/wx", "/w", false},
		{"/w/../x", "/w", false},
		{"relative", "/w", false},
	} {
		if got := workspacefiles.Contains(tc.path, tc.root); got != tc.want {
			t.Fatalf("Contains(%q, %q) = %v, want %v", tc.path, tc.root, got, tc.want)
		}
	}
}
