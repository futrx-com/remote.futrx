package containerinstall

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// futrxAppRunner deploys and controls packaged FutrX apps through one script
// inside the project container.
type futrxAppRunner struct {
	cli     containerCLI
	catalog Catalog
	// publicHost is the host name this server is reached at.
	publicHost string
}

// futrxAppSettings are the values of app.json Remote acts on.
type futrxAppSettings struct {
	Secrets []string `json:"secrets"`
}

// exitStatus is the exit status a failed command carries.
type exitStatus interface {
	ExitCode() int
}

//go:embed futrx_app.sh
var futrxAppScript string

var _ service.FutrxAppHost = (*Installer)(nil)

// run passes every value as an argument, never as shell source.
func (r futrxAppRunner) run(ctx context.Context, container, applicationID string, input io.Reader, mode string, arguments ...string) (string, error) {
	timeout := applications.ContainerControlTimeout
	if mode == "deploy" || mode == "start" || mode == "restore" {
		timeout = applications.FutrxAppDeployTimeout
	}
	args := []string{"bash", "-c", futrxAppScript, "futrx-app", mode, applicationID,
		applications.FutrxAppReleaseRoot, applications.FutrxAppDataRoot, applications.ServiceUnitRoot, applications.WorkspaceIdleRoot}
	return r.cli.execStdin(ctx, container, nil, timeout, input, append(args, arguments...)...)
}

// deploy installs the packaged release, starts it and lets it answer only
// after it served the expected build. A failure puts the previous release back.
func (r futrxAppRunner) deploy(ctx context.Context, spec service.InstallSpec) error {
	app, address := spec.Application, spec.Instance.FutrxApp
	if app.FutrxApp == nil {
		return nil
	}
	if address == nil || address.Port == 0 {
		return fmt.Errorf("%w: %s has no port", applications.ErrFutrxAppAddress, app.ID)
	}
	if r.publicHost == "" {
		return fmt.Errorf("start the FutrX app of %s: this server's public host name is unknown", app.ID)
	}
	files, err := r.catalog.FutrxAppFiles(app.ID)
	if err != nil {
		return fmt.Errorf("read the FutrX app of %s: %w", app.ID, err)
	}
	config, secrets, err := r.runtimeConfig(files[applications.FutrxAppConfigFile], address.Port)
	if err != nil {
		return err
	}
	files[applications.FutrxAppConfigFile] = config
	archive, err := packFutrxApp(files)
	if err != nil {
		return err
	}
	out, err := r.run(ctx, spec.Instance.ContainerName, app.ID, bytes.NewReader(archive), "deploy",
		strconv.Itoa(address.Port), app.FutrxApp.Build, secrets, strings.ReplaceAll(oneLine(app.Name), "%", "%%"), strconv.Itoa(applications.FutrxAppRestoredExit), app.ServiceName(), applications.ServiceConfigRoot, app.Version)
	if err == nil {
		return nil
	}
	var status exitStatus
	if errors.As(err, &status) && status.ExitCode() == applications.FutrxAppRestoredExit {
		return fmt.Errorf("%w; output: %s", applications.ErrFutrxAppRestored, tail(out))
	}
	return fmt.Errorf("start the FutrX app of %s: %w; output: %s", app.ID, err, tail(out))
}

// start brings an installed release back. It reports false when this build is
// not in the container, which then needs an installation.
func (r futrxAppRunner) start(ctx context.Context, spec service.InstallSpec) (bool, error) {
	if spec.Application.FutrxApp == nil {
		return true, nil
	}
	out, err := r.run(ctx, spec.Instance.ContainerName, spec.Application.ID, nil, "start", spec.Application.FutrxApp.Build)
	if err != nil {
		return false, fmt.Errorf("start the FutrX app of %s: %w; output: %s", spec.Application.ID, err, tail(out))
	}
	return strings.TrimSpace(out) != "missing", nil
}

// hold keeps a copy of the service that accompanies the installed release, so
// that a failed update can put both back. The deployment drops the copy.
func (r futrxAppRunner) hold(ctx context.Context, spec service.InstallSpec) error {
	if spec.Application.FutrxApp == nil || spec.Instance.FutrxAppBuild() == "" {
		return nil
	}
	if out, err := r.run(ctx, spec.Instance.ContainerName, spec.Application.ID, nil, "hold", spec.Instance.ServiceName, applications.ServiceConfigRoot, spec.Application.ServiceName()); err != nil {
		return fmt.Errorf("keep the previous service of %s: %w; output: %s", spec.Application.ID, err, tail(out))
	}
	return nil
}

// restore puts the release the instance records, and its service, back after
// a failed update to spec.Application. It reports false without that release.
func (r futrxAppRunner) restore(ctx context.Context, spec service.InstallSpec) (bool, error) {
	out, err := r.run(ctx, spec.Instance.ContainerName, spec.Application.ID, nil, "restore",
		spec.Instance.FutrxAppBuild(), spec.Instance.ServiceName, applications.ServiceConfigRoot, spec.Instance.ApplicationVersion)
	if err != nil {
		return false, fmt.Errorf("restore the previous version of %s: %w; output: %s", spec.Application.ID, err, tail(out))
	}
	return strings.HasSuffix(strings.TrimSpace(out), "restored"), nil
}

// stop turns the server off for good and confirms it. Nothing runs in a
// container that is not running.
func (r futrxAppRunner) stop(ctx context.Context, spec service.InstallSpec) error {
	state, err := r.cli.state(ctx, spec.Instance.ContainerName)
	if err != nil {
		return err
	}
	if state != "running" {
		return nil
	}
	if out, err := r.run(ctx, spec.Instance.ContainerName, spec.Instance.ApplicationID, nil, "stop"); err != nil {
		return fmt.Errorf("stop the FutrX app of %s: %w; output: %s", spec.Instance.ApplicationID, err, tail(out))
	}
	return nil
}

// remove retires the server and its releases, and keeps what it saved.
func (r futrxAppRunner) remove(ctx context.Context, spec service.InstallSpec) error {
	if spec.Instance.FutrxAppBuild() == "" {
		return nil
	}
	if out, err := r.run(ctx, spec.Instance.ContainerName, spec.Instance.ApplicationID, nil, "remove", applications.ServiceConfigRoot); err != nil {
		return fmt.Errorf("remove the FutrX app of %s: %w; output: %s", spec.Instance.ApplicationID, err, tail(out))
	}
	return nil
}

// inspect tells whether the release is installed and serves its own build.
func (r futrxAppRunner) inspect(ctx context.Context, spec service.InstallSpec) (service.ProjectAppState, error) {
	out, err := r.run(ctx, spec.Instance.ContainerName, spec.Application.ID, nil, "inspect", spec.Application.FutrxApp.Build)
	if err != nil {
		return service.ProjectAppState{}, fmt.Errorf("inspect the FutrX app of %s: %w", spec.Application.ID, err)
	}
	switch strings.TrimSpace(out) {
	case "missing":
		return service.ProjectAppState{}, nil
	case "inactive":
		return service.ProjectAppState{Installed: true}, nil
	case "ready":
		return service.ProjectAppState{Installed: true, Healthy: true}, nil
	}
	return service.ProjectAppState{}, fmt.Errorf("unexpected FutrX app check result")
}

// runtimeConfig completes app.json with this server's host and the assigned
// port, and returns the secrets file when the app names any. Remote opens the
// app in its own tab, so no other site may embed it.
func (r futrxAppRunner) runtimeConfig(raw []byte, port int) ([]byte, string, error) {
	var settings futrxAppSettings
	values := map[string]any{}
	if err := errors.Join(json.Unmarshal(raw, &settings), json.Unmarshal(raw, &values)); err != nil {
		return nil, "", fmt.Errorf("read %s: %w", applications.FutrxAppConfigFile, err)
	}
	values["host"], values["port"], values["frameAncestors"] = r.publicHost, port, []string{}
	config, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return nil, "", err
	}
	if len(settings.Secrets) == 0 {
		return config, "", nil
	}
	return config, applications.FutrxAppSecretsFile, nil
}

// packFutrxApp archives the release files in a stable order.
func packFutrxApp(files map[string][]byte) ([]byte, error) {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var archive bytes.Buffer
	compressed, err := gzip.NewWriterLevel(&archive, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	writer := tar.NewWriter(compressed)
	for _, name := range names {
		header := &tar.Header{Typeflag: tar.TypeReg, Name: name, Size: int64(len(files[name])), Mode: 0o644}
		if err := writer.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := writer.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err := errors.Join(writer.Close(), compressed.Close()); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}

// oneLine joins the words of value with single spaces.
func oneLine(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
