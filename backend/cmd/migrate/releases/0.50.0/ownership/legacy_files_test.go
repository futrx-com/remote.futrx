package ownership

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the actual receipt conversion with small fixture bytes in place
// of the platform-specific Go executable and the old published skill.
func TestLegacyOwnership(t *testing.T) {
	for _, kind := range []string{"commands", "skills"} {
		for _, scenario := range []string{"unchanged", "edited", "wrong-marker", "symlink", "claimed", "absent", "existing-receipt"} {
			t.Run(kind+"/"+scenario, func(t *testing.T) {
				dir := t.TempDir()
				root := filepath.Join(dir, "files")
				base := filepath.Join(dir, "app")
				receipt := base + "." + kind + "/tool"
				file := root + "/tool"
				marker, build := base+".build", "1.0.0+1234567890abcdef"
				digest := fmt.Sprintf("%x", sha256.Sum256([]byte("original")))
				if kind == "skills" {
					marker = file + "/.skill.sha256"
					file += "/SKILL.md"
					build = digest
				}
				write := func(path, s string) {
					t.Helper()
					if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(s), 0644); err != nil {
						t.Fatal(err)
					}
				}
				run := func(mode string, args ...string) error {
					t.Helper()
					argv := []string{"../../../../../internal/modules/applications/integration/containerinstall/managed_files.sh", mode, base, kind, root, "tool"}
					if mode == "adopt" {
						argv = []string{"adopt.sh", base, kind, root, "tool"}
					}
					cmd := exec.CommandContext(t.Context(), "bash", append(argv, args...)...)
					if out, err := cmd.CombinedOutput(); err != nil {
						return fmt.Errorf("%w: %s", err, out)
					}
					return nil
				}
				if scenario != "absent" {
					write(file, "original")
					write(marker, build)
				}
				switch scenario {
				case "edited":
					write(file, "local")
				case "wrong-marker":
					write(marker, "other")
				case "claimed":
					write(dir+"/other."+kind+"/tool", "another app")
				case "existing-receipt":
					write(receipt, "previous")
				case "symlink":
					if err := os.Rename(file, file+".saved"); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(file+".saved", file); err != nil {
						t.Fatal(err)
					}
				}
				err := run("adopt", digest, build)
				switch scenario {
				case "unchanged", "absent":
					if err != nil {
						t.Fatal(err)
					}
					if err := run("adopt", digest, build); err != nil {
						t.Fatal(err)
					}
					if err := run("check"); err != nil {
						t.Fatal(err)
					}
					if scenario == "unchanged" {
						write(file, "local")
						if err := run("adopt", digest, build); err != nil {
							t.Fatal(err)
						}
						if err := run("check"); err == nil {
							t.Fatal("renewed receipt after edit")
						}
					}
				case "existing-receipt":
					if got, e := os.ReadFile(receipt); e != nil || string(got) != "previous" {
						t.Fatalf("replaced existing receipt: %q %v", got, e)
					}
				default:
					if err == nil || !strings.Contains(err.Error(), "Managed file conflict") {
						t.Fatalf("expected conflict: %v", err)
					}
					if _, e := os.Lstat(receipt); !os.IsNotExist(e) {
						t.Fatal("claimed unverified file")
					}
				}
			})
		}
	}
}
