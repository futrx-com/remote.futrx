package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const (
	old          = "0123456789abcdef0123456789abcdef"
	chatgpt      = `{"auth_mode":"chatgpt","OPENAI_API_KEY":null,"tokens":{"access_token":"sample","refresh_token":"old"}}`
	subscription = `{"claudeAiOauth":{"accessToken":"sample","refreshToken":"old"}}`
)

func put(t *testing.T, name, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, name, value string) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil || string(data) != value {
		t.Fatalf("unexpected change to %s: %v", name, err)
	}
}

func TestOnlyLegacyProjectTokensAreRemoved(t *testing.T) {
	for _, tc := range []struct{ name, provider, file, login string }{
		{"codex", "codex", "auth.json", chatgpt},
		{"nested codex", "codex", ".codex/auth.json", chatgpt},
		{"claude", "claude", ".credentials.json", subscription},
		{"previous claude name", "claude", "credentials.json", subscription},
		{"kimi", "kimi", "credentials/kimi-code-env-0123456789abcdef.json", `{"access_token":"sample","expires_at":42}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			host, projects := filepath.Join(root, "home"), filepath.Join(root, "projects")
			vault := filepath.Join(root, "agent-accounts.json")
			put(t, vault, `{"providers":{"saved":"unchanged"}}`)
			p := []provider{{tc.provider, host}}
			var removed []string
			keep := map[string]string{vault: `{"providers":{"saved":"unchanged"}}`}
			for i, base := range []string{host, filepath.Join(projects, "site", "agent-home", tc.provider)} {
				scope := filepath.Join(base, "run-accounts", old)
				login := filepath.Join(scope, tc.file)
				put(t, login, tc.login)
				removed = append(removed, login)
				keep[filepath.Join(base, tc.file)] = tc.login
				keep[filepath.Join(base, "run-accounts", "project-"+old, tc.file)] = tc.login
				keep[filepath.Join(base, "run-accounts", "other", tc.file)] = tc.login
				// The host-only scope and project-only scope intentionally differ.
				keep[filepath.Join(base, "run-accounts", strings.Repeat(string(rune('a'+i)), 32), tc.file)] = tc.login
				for _, path := range []string{"sessions/2026/01/01/rollout-x.jsonl", ".codex/sessions/rollout.jsonl", "projects/work/memory/MEMORY.md", "plugins/cache/file", ".claude.json", "settings.json", "credentials/notes.json", "workspace/auth.json"} {
					keep[filepath.Join(scope, path)] = "unchanged"
				}
				if tc.provider == "codex" && tc.file == "auth.json" {
					delete(keep, filepath.Join(scope, ".codex/sessions/rollout.jsonl"))
				}
			}
			for name, value := range keep {
				put(t, name, value)
			}
			preview, err := cleanup(root, projects, p, false)
			if err != nil || preview.pairs != 1 || preview.removed != 2 || preview.updated != 0 {
				t.Fatalf("preview %+v: %v", preview, err)
			}
			for _, name := range removed {
				check(t, name, tc.login)
			}
			if _, err := os.Lstat(filepath.Join(root, ".conversations.lock")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("preview wrote a lock")
			}
			result, err := cleanup(root, projects, p, true)
			if err != nil || result != preview {
				t.Fatalf("apply %+v: %v", result, err)
			}
			for _, name := range removed {
				if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("login retained")
				}
				if info, err := os.Stat(filepath.Dir(name)); err != nil || !info.IsDir() {
					t.Fatal("resume directory removed")
				}
			}
			retry, err := cleanup(root, projects, p, true)
			if err != nil || retry.removed+retry.updated != 0 {
				t.Fatalf("retry %+v: %v", retry, err)
			}
			for name, value := range keep {
				check(t, name, value)
			}
		})
	}
}

func TestMixedCredentialsAndBusyBackend(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "agent-accounts.json"), "{}")
	p := []provider{{"claude", filepath.Join(root, "home")}}
	host := filepath.Join(p[0].home, "run-accounts", old, ".credentials.json")
	project := filepath.Join(root, "site", "agent-home", "claude", "run-accounts", old, ".credentials.json")
	mixed := `{"claudeAiOauth":{"accessToken":"remove"},"mcpOAuth":{"server":"keep"}}`
	put(t, host, mixed)
	put(t, project, mixed)
	lock, err := os.Create(filepath.Join(root, ".conversations.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := cleanup(root, root, p, true); !errors.Is(err, unix.EWOULDBLOCK) {
		t.Fatalf("missing backend lock: %v", err)
	}
	check(t, host, mixed)
	check(t, project, mixed)
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		if err := os.Chown(project, 100000, 100000); err != nil {
			t.Fatal(err)
		}
	}
	result, err := cleanup(root, root, p, true)
	if err != nil || result.updated != 2 || result.removed != 0 {
		t.Fatalf("mixed %+v: %v", result, err)
	}
	for _, path := range []string{host, project} {
		check(t, path, `{"mcpOAuth":{"server":"keep"}}`)
		var st unix.Stat_t
		if err := unix.Stat(path, &st); err != nil || st.Mode&0777 != 0600 {
			t.Fatal("private permissions lost")
		}
		if os.Geteuid() == 0 && path == project && (st.Uid != 100000 || st.Gid != 100000) {
			t.Fatal("mapped owner lost")
		}
	}
}

func TestSkipUntrustedPathsAndUnrecognizedFiles(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "agent-accounts.json"), "{}")
	p := []provider{{"codex", filepath.Join(root, "home")}}
	base := filepath.Join(root, "site", "agent-home", "codex", "run-accounts")
	host := filepath.Join(p[0].home, "run-accounts")
	external := filepath.Join(root, "other", "auth.json")
	put(t, external, chatgpt)
	malformed := filepath.Join(base, old, "auth.json")
	put(t, malformed, "{")
	put(t, filepath.Join(host, old, "auth.json"), `{"auth_mode":"apikey","OPENAI_API_KEY":"keep"}`)
	for i := range 4 {
		id := strings.Repeat(string(rune('a'+i)), 32)
		put(t, filepath.Join(host, id, "auth.json"), chatgpt)
		if i == 0 {
			if err := os.Symlink(filepath.Dir(external), filepath.Join(base, id)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		dir := filepath.Join(base, id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "auth.json")
		switch i {
		case 1:
			if err := os.Symlink(external, target); err != nil {
				t.Fatal(err)
			}
		case 2:
			if err := os.Link(external, target); err != nil {
				t.Fatal(err)
			}
		case 3:
			if err := unix.Mkfifo(target, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	result, err := cleanup(root, root, p, true)
	if err != nil || result.skipped != 5 {
		t.Fatalf("special entries %+v: %v", result, err)
	}
	check(t, external, chatgpt)
	check(t, malformed, "{")
	check(t, filepath.Join(host, old, "auth.json"), `{"auth_mode":"apikey","OPENAI_API_KEY":"keep"}`)
	check(t, filepath.Join(host, strings.Repeat("a", 32), "auth.json"), chatgpt)
}

func TestFreshInstallationDoesNothing(t *testing.T) {
	root := t.TempDir()
	if result, err := cleanup(root, root, nil, true); err != nil || result != (report{}) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatal("unexpected files on fresh install")
	}
}
