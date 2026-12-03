package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const generated = "original instructions\n"

func TestRetireLegacyFiles(t *testing.T) {
	for _, scenario := range []string{"clean", "edited", "symlink", "unmarked", "interrupted", "changed-while-staged"} {
		t.Run(scenario, func(t *testing.T) {
			home := t.TempDir()
			for _, name := range []string{".claude", ".codex", ".minimax"} {
				if err := os.Mkdir(filepath.Join(home, name), 0700); err != nil {
					t.Fatal(err)
				}
			}
			claude := filepath.Join(home, ".claude", "CLAUDE.md")
			codex := filepath.Join(home, ".codex", "AGENTS.md")
			marker := filepath.Join(home, ".claude", ".agents-md.sha256")
			minimax := filepath.Join(home, ".minimax", "AGENTS.md")
			miniMarker := filepath.Join(home, ".minimax", ".agents-md.sha256")
			checksum := fmt.Sprintf("%x\n", sha256.Sum256([]byte(generated)))

			write := func(name, content string) {
				t.Helper()
				if err := os.WriteFile(name, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			rename := func(old, new string) {
				t.Helper()
				if err := os.Rename(old, new); err != nil {
					t.Fatal(err)
				}
			}
			const suffix = ".remote-retire-0.40.0"
			write(claude, generated)
			write(minimax, generated)
			write(miniMarker, checksum)
			if scenario != "unmarked" {
				write(marker, checksum)
			}
			switch scenario {
			case "symlink":
				if err := os.Symlink(claude, codex); err != nil {
					t.Fatal(err)
				}
			case "edited":
				write(codex, "my notes")
			default:
				write(codex, generated)
			}
			if scenario == "interrupted" || scenario == "changed-while-staged" {
				rename(marker, marker+suffix)
				rename(codex, codex+suffix)
				if scenario == "changed-while-staged" {
					write(codex+suffix, "my notes")
				}
			}
			script, err := releases.ReadFile("releases/0.40.0/migrate.sh")
			if err != nil {
				t.Fatal(err)
			}
			// A crash after execution but before host acknowledgement can replay
			// a completely successful script.
			for range 2 {
				cmd := exec.Command("sh", "-eu", "-s")
				cmd.Env = append(os.Environ(), "HOME="+home)
				cmd.Stdin = strings.NewReader(string(script))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("script: %v: %s", err, output)
				}
			}
			absent := func(path string) {
				t.Helper()
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("%s still exists or stat failed: %v", path, err)
				}
			}
			for _, p := range []string{minimax, miniMarker, marker + suffix, claude + suffix, codex + suffix} {
				absent(p)
			}
			if scenario == "clean" || scenario == "interrupted" {
				for _, p := range []string{claude, codex, marker} {
					absent(p)
				}
				return
			}
			want := generated
			if scenario == "edited" || scenario == "changed-while-staged" {
				want = "my notes"
			}
			for f, content := range map[string]string{claude: generated, codex: want} {
				b, err := os.ReadFile(f)
				if err != nil || string(b) != content {
					t.Fatalf("expected preserved %s, got %q, %v", f, b, err)
				}
			}
			if scenario == "symlink" {
				if target, err := os.Readlink(codex); err != nil || target != claude {
					t.Fatalf("link %q: %v", target, err)
				}
			}
			if scenario == "unmarked" {
				absent(marker)
			} else {
				if b, err := os.ReadFile(marker); err != nil || string(b) != checksum {
					t.Fatalf("marker %q: %v", b, err)
				}
			}
		})
	}
}
