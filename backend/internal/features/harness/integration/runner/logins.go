package runner

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// loginFiles is where one CLI home on the host keeps a file-based login: the
// path of each credential file, by its name in Credentials.Files, in that
// order.
type loginFiles struct {
	names []string
	paths map[string]string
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
	return files
}

// homeLoginFiles returns where the host CLI home home, which the CLI runs in
// with Home.EnvVar set, keeps method's login: every file inside it.
func homeLoginFiles(method adapter.SignInMethod, home string) loginFiles {
	files := loginFiles{names: slices.Clone(method.Credentials.Files), paths: map[string]string{}}
	for _, file := range method.Credentials.Files {
		files.paths[file] = filepath.Join(home, file)
	}
	return files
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

// read returns the contents of each file that exists, by name.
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
	return contents, nil
}

// write replaces each file contents names, in order, each atomically and
// private. When one cannot be written, the files written before it get
// their previous contents back, so the home never mixes two logins; a
// failed restore is reported with the write error.
func (f loginFiles) write(contents map[string][]byte) error {
	previous := map[string][]byte{}
	var written []string
	for _, name := range f.names {
		data, ok := contents[name]
		if !ok {
			continue
		}
		file := f.paths[name]
		old, err := os.ReadFile(file)
		switch {
		case err == nil:
			previous[name] = old
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
		if err := replacePrivateFile(file, data); err != nil {
			return errors.Join(err, f.restore(written, previous))
		}
		written = append(written, name)
	}
	return nil
}

// restore gives each file of written its contents in previous, or removes
// it when it had none.
func (f loginFiles) restore(written []string, previous map[string][]byte) error {
	var errs []error
	for _, name := range written {
		if data, ok := previous[name]; ok {
			errs = append(errs, replacePrivateFile(f.paths[name], data))
		} else if err := os.Remove(f.paths[name]); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("restore the previous login: %w", err)
	}
	return nil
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
