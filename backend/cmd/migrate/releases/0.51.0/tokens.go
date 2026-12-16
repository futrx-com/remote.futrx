package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

const maxLoginBytes = 1 << 20

type object = map[string]json.RawMessage

// strip removes only a recognized subscription login. In particular Claude
// stores unrelated MCP OAuth credentials alongside claudeAiOauth.
func strip(provider string, data []byte) (remaining []byte, recognized bool) {
	var fields object
	if json.Unmarshal(data, &fields) != nil {
		return nil, false
	}
	switch provider {
	case "codex":
		var tokens object
		if json.Unmarshal(fields["tokens"], &tokens) != nil || !hasToken(tokens, "access_token", "refresh_token", "id_token") {
			return nil, false
		}
		if mode := string(fields["auth_mode"]); mode != "" && mode != `"chatgpt"` {
			return nil, false
		}
		delete(fields, "tokens")
		delete(fields, "auth_mode")
		delete(fields, "last_refresh")
		if string(fields["OPENAI_API_KEY"]) == "null" {
			delete(fields, "OPENAI_API_KEY")
		}
	case "claude":
		var oauth object
		if json.Unmarshal(fields["claudeAiOauth"], &oauth) != nil || !hasToken(oauth, "accessToken", "refreshToken") {
			return nil, false
		}
		delete(fields, "claudeAiOauth")
		delete(fields, "organizationUuid")
	case "kimi":
		if !hasToken(fields, "access_token", "refresh_token") {
			return nil, false
		}
		for _, key := range []string{"access_token", "refresh_token", "expires_at", "expires_in", "token_type", "scope"} {
			delete(fields, key)
		}
	default:
		return nil, false
	}
	if len(fields) == 0 {
		return nil, true
	}
	b, err := json.Marshal(fields)
	return b, err == nil
}

func hasToken(fields object, names ...string) bool {
	for _, name := range names {
		var value string
		if json.Unmarshal(fields[name], &value) == nil && value != "" {
			return true
		}
	}
	return false
}

// cleanFile ignores links, non-files, malformed and oversized documents.
// Never print or return credential contents in an error.
func (r *report) cleanFile(dir *os.File, provider, name string, apply bool) error {
	parent := int(dir.Fd())
	var info unix.Stat_t
	err := unix.Fstatat(parent, name, &info, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode&unix.S_IFMT != unix.S_IFREG || info.Nlink != 1 || info.Size > maxLoginBytes {
		r.skipped++
		return nil
	}
	fd, err := unix.Openat(parent, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var current unix.Stat_t
	if err := unix.Fstat(fd, &current); err != nil {
		return err
	}
	if current.Dev != info.Dev || current.Ino != info.Ino {
		return errors.New("credential changed during cleanup")
	}
	b, err := io.ReadAll(io.LimitReader(file, maxLoginBytes+1))
	if err != nil {
		return err
	}
	rest, ok := strip(provider, b)
	if !ok || len(b) > maxLoginBytes {
		r.skipped++
		return nil
	}
	if len(rest) == 0 {
		r.removed++
	} else {
		r.updated++
	}
	if !apply {
		return nil
	}
	if err := unix.Fstatat(parent, name, &current, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if current.Dev != info.Dev || current.Ino != info.Ino || current.Ctim != info.Ctim || current.Nlink != 1 {
		return errors.New("credential changed during cleanup")
	}
	if len(rest) == 0 {
		return unix.Unlinkat(parent, name, 0)
	}
	return replaceMixed(parent, name, info, rest)
}

// replaceMixed atomically preserves the other logins and the container's
// mapped owner. The replacement only ever contains the retained fields.
func replaceMixed(dir int, name string, original unix.Stat_t, data []byte) error {
	tmp := ".login-cleanup-" + rand.Text()
	fd, err := unix.Openat(dir, tmp, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(dir, tmp, 0)
	f := os.NewFile(uintptr(fd), tmp)
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Chown(int(original.Uid), int(original.Gid)); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return unix.Renameat(dir, tmp, dir, name)
}
