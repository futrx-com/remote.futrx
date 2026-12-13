package credentials

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service"
)

// fileSynchronizer owns fixed host/container credential file sets.
type fileSynchronizer struct {
	runner corelxd.Runner
}

// ensure pushes the spec's host credential files into the container when the
// host copy is newer. It fails before changing the container if any
// PushRequired host file is missing, and skips missing optional files.
func (s *fileSynchronizer) ensure(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	if !s.runner.Available() {
		return corelxd.ErrUnavailable
	}
	if err := validateCredentialSpec(spec); err != nil {
		return err
	}

	for _, device := range spec.LegacyDevices {
		_, _ = corelxd.RunWithTimeout(ctx, s.runner, queryTimeout, "config", "device", "remove", containerName, device)
	}

	// Gate: every PushRequired host file must exist before we touch the
	// container further. An unauthenticated provider should not leave
	// half-created dirs behind.
	for _, file := range spec.Files {
		if !file.PushRequired {
			continue
		}
		if _, err := os.Stat(file.HostPath); err != nil {
			return fmt.Errorf("host file missing (provider not authenticated yet?): %s", file.HostPath)
		}
	}

	pctx, cancel := context.WithTimeout(ctx, authPushTimeout)
	defer cancel()

	if spec.ContainerDir != "" {
		if out, err := s.runner.Run(pctx, "exec", containerName, "--",
			"install", "-d", "-m", "700", spec.ContainerDir); err != nil {
			return fmt.Errorf("mkdir %s in container: %w; output: %s",
				spec.ContainerDir, err, out)
		}
	}

	for _, file := range spec.Files {
		if _, err := os.Stat(file.HostPath); err != nil {
			// PushRequired files were already gated above; only optional
			// files can still be missing here, and we silently skip them.
			continue
		}
		if err := s.pushIfNewer(pctx, file, containerName); err != nil {
			return fmt.Errorf("push %s: %w", file.ContainerPath, err)
		}
	}
	return nil
}

// syncFromContainer pulls the spec's container credential files back to the
// host, marking each pulled file private and freshly modified. Missing
// optional files are skipped; a missing PullRequired file is an error.
func (s *fileSynchronizer) syncFromContainer(ctx context.Context, containerName string, spec service.CredentialSpec) error {
	if !s.runner.Available() {
		return corelxd.ErrUnavailable
	}
	if err := validateCredentialSpec(spec); err != nil {
		return err
	}

	if spec.HostDir != "" {
		if err := os.MkdirAll(spec.HostDir, 0o700); err != nil {
			return fmt.Errorf("create host dir %s: %w", spec.HostDir, err)
		}
		_ = os.Chmod(spec.HostDir, 0o700)
	}

	pctx, cancel := context.WithTimeout(ctx, authPushTimeout)
	defer cancel()

	for _, file := range spec.Files {
		if out, err := s.runner.Run(pctx, "exec", containerName, "--", "test", "-f", file.ContainerPath); err != nil {
			if file.PullRequired {
				return fmt.Errorf("container file missing %s: %w; output: %s",
					file.ContainerPath, err, out)
			}
			continue
		}
		if out, err := s.runner.Run(pctx, "file", "pull", containerName+file.ContainerPath, file.HostPath); err != nil {
			return fmt.Errorf("pull %s: %w; output: %s",
				file.ContainerPath, err, out)
		}
		_ = os.Chmod(file.HostPath, 0o600)
		now := time.Now()
		_ = os.Chtimes(file.HostPath, now, now)
	}
	return nil
}

// validateCredentialSpec reports an error when spec has no name or no files.
func validateCredentialSpec(spec service.CredentialSpec) error {
	if spec.Name == "" {
		return errors.New("auth bundle: Name is required")
	}
	if len(spec.Files) == 0 {
		return fmt.Errorf("auth bundle %q: at least one file required", spec.Name)
	}
	return nil
}

// pushIfNewer pushes the host file into the container, with mode 600 unless
// the file sets another. It skips the push when the container copy is at least
// as new, unless the host file is authoritative.
func (s *fileSynchronizer) pushIfNewer(ctx context.Context, file service.CredentialFile, containerName string) error {
	hostInfo, err := os.Stat(file.HostPath)
	if err != nil {
		return err
	}

	shouldPush := true
	if !file.HostAuthoritative {
		if out, err := s.runner.Run(ctx, "exec", containerName, "--", "stat", "-c", "%Y", file.ContainerPath); err == nil {
			if containerUnix, parseErr := strconv.ParseInt(strings.TrimSpace(out), 10, 64); parseErr == nil {
				shouldPush = hostInfo.ModTime().Unix() > containerUnix
			}
		}
	}
	if !shouldPush {
		return nil
	}

	mode := file.Mode
	if mode == "" {
		mode = "600"
	}
	if out, err := s.runner.Run(ctx, "file", "push", "--mode="+mode, file.HostPath, containerName+file.ContainerPath); err != nil {
		return fmt.Errorf("lxc file push: %w; output: %s", err, out)
	}
	return nil
}
