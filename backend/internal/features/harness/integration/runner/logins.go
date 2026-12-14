package runner

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// loginFiles is where one CLI home on the host keeps a file-based login: the
// path of each credential file, by its name in Credentials.Files, in that
// order, and the credential folder (Credentials.Directory), whose files are
// named by their path relative to the home, such as "credentials/token.json".
type loginFiles struct {
	names []string
	paths map[string]string
	// folder is Credentials.Directory, or empty, and folderPath where the
	// home keeps it.
	folder     string
	folderPath string
}

// hostLoginFiles returns where the host's default CLI home keeps method's
// login. A file kept beside the home is beside it unless the server moved
// the home with Home.EnvVar, which moves the file into it.
func hostLoginFiles(manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment) loginFiles {
	inHome := len(manifest.Home.Beside) == 0 || lookupVariable(host.Variables(), manifest.Home.EnvVar) != ""
	files := loginFiles{names: slices.Clone(method.Credentials.Files), paths: map[string]string{}}
	for _, file := range method.Credentials.Files {
		files.paths[file] = loginFilePath(manifest, hostCLIHome(manifest, host), file, inHome, filepath.Join, filepath.Dir)
	}
	return files.withFolder(method, hostCLIHome(manifest, host))
}

// homeLoginFiles returns where the host CLI home home, which the CLI runs in
// with Home.EnvVar set, keeps method's login: every file inside it.
func homeLoginFiles(method adapter.SignInMethod, home string) loginFiles {
	files := loginFiles{names: slices.Clone(method.Credentials.Files), paths: map[string]string{}}
	for _, file := range method.Credentials.Files {
		files.paths[file] = filepath.Join(home, file)
	}
	return files.withFolder(method, home)
}

// loginFilePath returns where the CLI home home keeps the credential file
// file, with join and dir of the host's or a container's path syntax: in
// the home, or beside it in the folder holding it when file is kept beside
// the home and inHome is false, because Home.EnvVar is unset there.
func loginFilePath(manifest adapter.Manifest, home, file string, inHome bool, join func(...string) string, dir func(string) string) string {
	if !inHome && slices.Contains(manifest.Home.Beside, file) {
		return join(dir(home), file)
	}
	return join(home, file)
}

// withFolder returns f with method's credential folder, if it has one,
// inside the CLI home home.
func (f loginFiles) withFolder(method adapter.SignInMethod, home string) loginFiles {
	if folder := method.Credentials.Directory; folder != "" {
		f.folder, f.folderPath = folder, filepath.Join(home, filepath.FromSlash(folder))
	}
	return f
}

// read returns the contents of each file that exists, by name, and of each
// regular file directly inside the credential folder.
func (f loginFiles) read() (map[string][]byte, error) {
	contents := map[string][]byte{}
	for _, name := range f.names {
		data, err := os.ReadFile(f.paths[name])
		switch {
		case err == nil:
			contents[name] = data
		case !errors.Is(err, os.ErrNotExist):
			return nil, err
		}
	}
	names, err := f.folderFiles()
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		data, err := os.ReadFile(f.path(name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err == nil {
			contents[name] = data
		}
	}
	return contents, nil
}

// write replaces each file contents names, in order, each atomically and
// private. The credential folder ends up holding exactly the folder files
// contents names: the others are removed. When one cannot be written or
// removed, the files changed before it get their previous contents back, so
// the home never mixes two logins; a failed restore is reported with the
// write error.
func (f loginFiles) write(contents map[string][]byte) error {
	names := slices.Clone(f.names)
	var stale []string
	if f.folder != "" {
		existing, err := f.folderFiles()
		if err != nil {
			return err
		}
		for name := range contents {
			if f.inFolder(name) {
				names = append(names, name)
			} else if !slices.Contains(f.names, name) {
				return fmt.Errorf("%w: %q is not a credential file", ErrForeignLoginFile, name)
			}
		}
		slices.Sort(names[len(f.names):])
		for _, name := range existing {
			if _, kept := contents[name]; !kept {
				stale = append(stale, name)
			}
		}
	}
	previous := map[string][]byte{}
	var changed []string
	// keep records name's contents before it changes, for restore.
	keep := func(name string) error {
		old, err := os.ReadFile(f.path(name))
		switch {
		case err == nil:
			previous[name] = old
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
		return nil
	}
	for _, name := range names {
		data, ok := contents[name]
		if !ok {
			continue
		}
		if err := keep(name); err != nil {
			return errors.Join(err, f.restore(changed, previous))
		}
		if err := replacePrivateFile(f.path(name), data); err != nil {
			return errors.Join(err, f.restore(changed, previous))
		}
		changed = append(changed, name)
	}
	for _, name := range stale {
		if err := keep(name); err != nil {
			return errors.Join(err, f.restore(changed, previous))
		}
		if err := os.Remove(f.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(err, f.restore(changed, previous))
		}
		changed = append(changed, name)
	}
	return nil
}

// restore gives each file of changed its contents in previous, or removes
// it when it had none.
func (f loginFiles) restore(changed []string, previous map[string][]byte) error {
	var errs []error
	for _, name := range changed {
		if data, ok := previous[name]; ok {
			errs = append(errs, replacePrivateFile(f.path(name), data))
		} else if err := os.Remove(f.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("restore the previous login: %w", err)
	}
	return nil
}

// location returns where the login is written, for messages: the first
// credential file, or else the credential folder.
func (f loginFiles) location() string {
	if len(f.names) > 0 {
		return f.paths[f.names[0]]
	}
	return f.folderPath
}

// path returns where the file name, a credential file or one inside the
// credential folder, is kept.
func (f loginFiles) path(name string) string {
	if file, ok := f.paths[name]; ok {
		return file
	}
	return filepath.Join(f.folderPath, filepath.FromSlash(strings.TrimPrefix(name, f.folder+"/")))
}

// inFolder reports whether name is a file directly inside the credential
// folder: the folder, a slash, and a plain file name.
func (f loginFiles) inFolder(name string) bool {
	if f.folder == "" {
		return false
	}
	file, ok := strings.CutPrefix(name, f.folder+"/")
	return ok && file != "" && file != "." && file != ".." && !strings.ContainsAny(file, "/\\\x00")
}

// folderFiles returns the names of the regular files directly inside the
// credential folder, sorted; none when there is no folder or it is missing.
func (f loginFiles) folderFiles() ([]string, error) {
	if f.folder == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(f.folderPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			names = append(names, f.folder+"/"+entry.Name())
		}
	}
	return names, nil
}

// replacePrivateFile replaces file atomically with data, readable by its
// owner only, creating its folder private when missing, so a CLI never
// reads a half-written login.
func replacePrivateFile(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), corestorage.DirMode); err != nil {
		return err
	}
	return corestorage.ReplaceFile(file, data, corestorage.FileMode)
}

// containerLoginPath returns where the container CLI home home keeps the
// credential file file; inHome says whether Home.EnvVar is set there.
func containerLoginPath(manifest adapter.Manifest, home, file string, inHome bool) string {
	return loginFilePath(manifest, home, file, inHome, path.Join, path.Dir)
}
