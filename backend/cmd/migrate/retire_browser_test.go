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

func TestRetireCoreBrowserFiles(t *testing.T) {
	script, err := releases.ReadFile("releases/0.42.0/migrate.sh")
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the embedded migration with small fixture bytes in a temporary workspace.
	digest := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	command := strings.NewReplacer(
		"cd /workspace\n", "cd \"$1\"\n",
		"7120992185ef6c85e60ea801ce5bf245f4551331c0c606c1317d5240144ba0ee", digest("legacy wrapper"),
		"78f1ff4cf5b17df3156d6b797ae15255d92be49b2ea0e8193e4c3a44e2b44ee9", digest("legacy skill"),
	).Replace(string(script))
	for _, scenario := range []string{"original", "edited", "unmarked", "marketplace", "symlink", "interrupted"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			write := func(name, content string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			wrapper := filepath.Join(root, "scripts/browser.mjs")
			marker := filepath.Join(root, ".agents/.browser-mjs.sha256")
			skill := filepath.Join(root, ".agents/skills/browser/SKILL.md")
			skillMarker := filepath.Join(filepath.Dir(skill), ".skill.sha256")
			write(wrapper, "legacy wrapper")
			write(skill, "legacy skill")
			write(skillMarker, digest("legacy skill"))
			if scenario != "unmarked" {
				write(marker, digest("legacy wrapper"))
			}
			switch scenario {
			case "edited":
				write(wrapper, "edited")
			case "marketplace":
				write(skill, "marketplace skill")
				write(skillMarker, digest("marketplace skill"))
			case "symlink":
				if err := os.Remove(wrapper); err != nil {
					t.Fatal(err)
				}
				target := filepath.Join(root, "project-copy")
				write(target, "legacy wrapper")
				if err := os.Symlink(target, wrapper); err != nil {
					t.Fatal(err)
				}
			case "interrupted":
				if err := os.Rename(wrapper, wrapper+".remote-retire-0.42.0"); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				if out, err := exec.Command("sh", "-ec", command, "migration", root).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			}
			check := func(name, want string) {
				t.Helper()
				data, err := os.ReadFile(name)
				if want == "" && os.IsNotExist(err) {
					return
				}
				if want == "" || err != nil || string(data) != want {
					t.Fatalf("%s: got %q, %v; want %q", name, data, err, want)
				}
			}
			switch scenario {
			case "edited":
				check(wrapper, "edited")
				check(marker, digest("legacy wrapper"))
			case "unmarked":
				check(wrapper, "legacy wrapper")
				check(marker, "")
			case "symlink":
				check(wrapper, "legacy wrapper")
				check(marker, digest("legacy wrapper"))
			default:
				check(wrapper, "")
				check(marker, "")
			}
			check(wrapper+".remote-retire-0.42.0", "")
			if scenario == "marketplace" {
				check(skill, "marketplace skill")
				check(skillMarker, digest("marketplace skill"))
			} else {
				check(skill, "")
				check(skillMarker, "")
			}
		})
	}
}
