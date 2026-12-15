package credentials

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service"
)

// directorySynchronizer owns dynamic credential directories whose
// provider may add or rotate an unknown set of files.
type directorySynchronizer struct {
	runner corelxd.Runner
	files  *fileSynchronizer
}

// ensure pushes each regular file in the host credential directory into the
// container when the host copy is newer or owns the entire login folder.
// Before transferring any files, create the configured
// container directories. With no host files it succeeds only if the spec
// allows container-only credentials and the container already has some.
func (s *directorySynchronizer) ensure(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	if !s.runner.Available() {
		return corelxd.ErrUnavailable
	}
	directory := spec.Directory
	files, err := regularCredentialFiles(directory.HostPath)
	if err != nil || len(files) == 0 {
		if directory.AllowContainerOnly && s.containerHasFiles(ctx, containerName, directory.ContainerPath) {
			return nil
		}
		if directory.MissingErrorFormat != "" {
			return errors.New(fmt.Sprintf(directory.MissingErrorFormat, containerName))
		}
		return fmt.Errorf("credential directory %s has no files", directory.HostPath)
	}

	pctx, cancel := context.WithTimeout(ctx, authPushTimeout)
	defer cancel()
	for _, path := range directory.ContainerDirs {
		if out, err := s.runner.Run(pctx, "exec", containerName, "--", "install", "-d", "-m", "700", path); err != nil {
			return fmt.Errorf("mkdir %s in container: %w; output: %s", path, err, out)
		}
	}
	if directory.ReplaceFiles {
		// This folder only holds the run's private credential copies. A
		// previous turn may have had a refresh token in an extra region
		// file, or written a credential within the same timestamp second.
		if out, err := s.runner.Run(pctx, "exec", containerName, "--", "find", directory.ContainerPath,
			"-mindepth", "1", "-maxdepth", "1", "(", "-type", "f", "-o", "-type", "l", ")", "-delete"); err != nil {
			return fmt.Errorf("replace the isolated credential files: %w; output: %s", err, out)
		}
	}
	for _, name := range files {
		file := service.CredentialFile{
			HostPath:          filepath.Join(directory.HostPath, name),
			ContainerPath:     directory.ContainerPath + "/" + name,
			Mode:              "600",
			HostAuthoritative: directory.ReplaceFiles,
		}
		if err := s.files.pushIfNewer(pctx, file, containerName); err != nil {
			return fmt.Errorf("push %s: %w", file.ContainerPath, err)
		}
	}
	return nil
}

// syncFromContainer pulls every file in the container credential directory
// back to the host directory, marking each pulled file private and freshly
// modified. A failed container listing is treated as nothing to pull.
func (s *directorySynchronizer) syncFromContainer(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	directory := spec.Directory
	if !s.runner.Available() {
		if directory.SyncUnavailableIsNoop {
			return nil
		}
		return corelxd.ErrUnavailable
	}
	if directory.SyncOnlyWhenHostHasFiles {
		if files, err := regularCredentialFiles(directory.HostPath); err != nil || len(files) == 0 {
			return nil
		}
	}

	pctx, cancel := context.WithTimeout(ctx, authPushTimeout)
	defer cancel()
	out, err := s.runner.Run(pctx, "exec", containerName, "--",
		"find", directory.ContainerPath, "-maxdepth", "1", "-type", "f", "-printf", "%f\n")
	if err != nil {
		return nil
	}
	for _, name := range strings.Fields(out) {
		containerPath := directory.ContainerPath + "/" + name
		hostPath := filepath.Join(directory.HostPath, name)
		if out, err := s.runner.Run(pctx, "file", "pull", containerName+containerPath, hostPath); err != nil {
			return fmt.Errorf("pull %s: %w; output: %s", containerPath, err, out)
		}
		_ = os.Chmod(hostPath, 0o600)
		now := time.Now()
		_ = os.Chtimes(hostPath, now, now)
	}
	return nil
}

// containerHasFiles reports whether the container path lists at least one
// entry.
func (s *directorySynchronizer) containerHasFiles(ctx context.Context, containerName, containerPath string) bool {
	out, err := corelxd.RunWithTimeout(ctx, s.runner, queryTimeout, "exec", containerName, "--",
		"sh", "-c", "ls -1 "+containerPath+" 2>/dev/null | head -1")
	return err == nil && strings.TrimSpace(out) != ""
}

// regularCredentialFiles returns the names of the regular files directly
// inside path.
func regularCredentialFiles(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			files = append(files, entry.Name())
		}
	}
	return files, nil
}
