// Command legacy-chat-tokens clears old project login copies. It never
// removes a directory. A directory is also the lookup key for native resume.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/sys/unix"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// Only these file-backed logins have matching host and persistent project
// homes. API keys and container-local homes have no such pair.
type provider struct {
	name, home string
}

type report struct {
	pairs, removed, updated, skipped int
}

var oldScope = regexp.MustCompile("^[0-9a-f]{32}$")

func main() {
	apply := flag.Bool("apply", false, "remove legacy subscription tokens with the backend stopped")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("unexpected argument")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	providers := []provider{
		{"codex", cliHome(home, "CODEX_HOME", ".codex")},
		{"claude", cliHome(home, "CLAUDE_CONFIG_DIR", ".claude")},
		{"kimi", cliHome(home, "KIMI_CODE_HOME", ".kimi-code")},
	}
	stats, err := cleanup(os.Getenv("DATA_DIR"), project.WorkspaceRoot, providers, *apply)
	if err != nil {
		log.Fatal(err)
	}
	mode := "preview"
	if *apply {
		mode = "applied"
	}
	fmt.Printf("Legacy chat token cleanup (%s): %d paired homes, %d file removals, %d mixed file updates, %d skipped\n",
		mode, stats.pairs, stats.removed, stats.updated, stats.skipped)
}

func cliHome(home, variable, fallback string) string {
	if value := os.Getenv(variable); value != "" {
		return value
	}
	return filepath.Join(home, fallback)
}

// cleanup never opens the account store for reading or writing. Require an
// established installation and take the backend's exclusive lock for apply.
func cleanup(data, projects string, providers []provider, apply bool) (report, error) {
	var stats report
	if !filepath.IsAbs(data) || !filepath.IsAbs(projects) {
		return stats, errors.New("absolute DATA_DIR and project root required")
	}
	store, err := os.Lstat(filepath.Join(data, harness.AccountsFile))
	if errors.Is(err, os.ErrNotExist) {
		return stats, nil
	}
	if err != nil {
		return stats, err
	}
	if !store.Mode().IsRegular() || store.Size() == 0 {
		return stats, errors.New("expected a regular saved account store")
	}
	if apply {
		lock, err := os.OpenFile(filepath.Join(data, ".conversations.lock"), os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
		if err != nil {
			return stats, err
		}
		defer lock.Close()
		if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
			return stats, fmt.Errorf("stop the backend before cleaning legacy chat tokens: %w", err)
		}
	}
	entries, err := os.ReadDir(projects)
	if errors.Is(err, os.ErrNotExist) {
		return stats, nil
	}
	if err != nil {
		return stats, err
	}
	for _, p := range providers {
		if !filepath.IsAbs(p.home) {
			return stats, fmt.Errorf("expected absolute %s home", p.name)
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			root := filepath.Join(projects, entry.Name(), "agent-home", p.name, "run-accounts")
			if err := stats.scan(p, root, apply); err != nil {
				return stats, fmt.Errorf("clean %s project tokens: %w", p.name, err)
			}
		}
	}
	return stats, nil
}

// directory rejects symlinks in every component, including those controlled
// by an unprivileged project. All file operations use the pinned directory.
func directory(path string) (*os.File, error) {
	fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOTDIR) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

// scan requires the old hash in both locations. Host-only conversations,
// project-* scopes, shared CLI settings and unrelated files stay untouched.
func (r *report) scan(p provider, root string, apply bool) error {
	dir, err := directory(root)
	if err != nil || dir == nil {
		return err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !oldScope.MatchString(entry.Name()) {
			continue
		}
		host := filepath.Join(p.home, "run-accounts", entry.Name())
		projectHome := filepath.Join(root, entry.Name())
		if err := r.pair(p.name, host, projectHome, apply); err != nil {
			return err
		}
	}
	return nil
}

func (r *report) pair(name, host, projectHome string, apply bool) error {
	left, err := directory(host)
	if err != nil || left == nil {
		return err
	}
	defer left.Close()
	right, err := directory(projectHome)
	if err != nil || right == nil {
		return err
	}
	defer right.Close()
	// The host determines the layout, just as it does for native resume.
	// An ambiguous layout must keep both login markers for the runner.
	subdir := ""
	switch name {
	case "codex":
		var info unix.Stat_t
		err := unix.Fstatat(int(left.Fd()), ".codex", &info, unix.AT_SYMLINK_NOFOLLOW)
		if err == nil {
			if info.Mode&unix.S_IFMT != unix.S_IFDIR {
				r.skipped++
				return nil
			}
			if err := unix.Fstatat(int(left.Fd()), "auth.json", &info, unix.AT_SYMLINK_NOFOLLOW); !errors.Is(err, unix.ENOENT) {
				r.skipped++
				return err
			}
			subdir = ".codex"
		} else if !errors.Is(err, unix.ENOENT) {
			return err
		}
	case "kimi":
		subdir = "credentials"
	}
	if subdir != "" {
		left, err = directory(filepath.Join(host, subdir))
		if err != nil || left == nil {
			return err
		}
		defer left.Close()
		right, err = directory(filepath.Join(projectHome, subdir))
		if err != nil || right == nil {
			return err
		}
		defer right.Close()
	}
	r.pairs++
	for _, dir := range []*os.File{left, right} {
		var names []string
		switch name {
		case "codex":
			names = []string{"auth.json"}
		case "claude":
			names = []string{".credentials.json", "credentials.json"}
		case "kimi":
			entries, err := dir.ReadDir(-1)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if matched, _ := filepath.Match("kimi-code-env-*.json", entry.Name()); matched {
					names = append(names, entry.Name())
				}
			}
		}
		for _, file := range names {
			if err := r.cleanFile(dir, name, file, apply); err != nil {
				return err
			}
		}
	}
	return nil
}
