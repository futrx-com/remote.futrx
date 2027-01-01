package service

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"runtime"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
)

// programs contains only verified executables for the current host.
type programs struct {
	host     []byte
	futrxApp []byte
	commands map[string][]byte
}

// loadPrograms verifies the installed binaries against the private package
// store's admission receipt on every catalog load. Source remains separate.
func loadPrograms(catalog fs.FS, root string, required bool) (programs, error) {
	data, err := fs.ReadFile(catalog, path.Join(root, applications.BinaryMarkerFile))
	if errors.Is(err, fs.ErrNotExist) {
		if required {
			return programs{}, fmt.Errorf("missing verified binary release, run the offline host migration")
		}
		// Earlier source packages could carry unrelated files under bin/.
		for _, dir := range []string{"bin/host", "bin/container", applications.FutrxAppBinary} {
			if _, err := fs.Stat(catalog, path.Join(root, dir)); !errors.Is(err, fs.ErrNotExist) {
				return programs{}, fmt.Errorf("%s requires a verified binary release", dir)
			}
		}
		return programs{}, nil
	}
	if err != nil {
		return programs{}, err
	}
	var receipt storage.BinaryReceipt
	if err = json.Unmarshal(data, &receipt); err != nil {
		return programs{}, err
	}
	r := receipt.Release
	if r.Target != runtime.GOOS+"/"+runtime.GOARCH || runtime.GOOS != "linux" {
		return programs{}, fmt.Errorf("incompatible target %q", r.Target)
	}
	if _, err := fs.Stat(catalog, path.Join(root, applications.BackendDir)); !errors.Is(err, fs.ErrNotExist) {
		return programs{}, fmt.Errorf("binary release cannot include backend source")
	}
	expected := map[string]bool{}
	if r.Host {
		expected["bin/host"] = true
	}
	if r.FutrxApp {
		expected[applications.FutrxAppBinary] = true
	}
	for _, cmd := range r.Commands {
		if !applications.ValidApplicationID(cmd) || expected["bin/container/"+cmd] {
			return programs{}, fmt.Errorf("invalid command %q", cmd)
		}
		expected["bin/container/"+cmd] = true
	}
	if len(expected) == 0 || len(expected) != len(receipt.Hashes) {
		return programs{}, fmt.Errorf("unexpected executable set")
	}
	result := programs{commands: map[string][]byte{}}
	remaining := int64(applications.MaxBinaryExpandedBytes)
	err = fs.WalkDir(catalog, path.Join(root, "bin"), func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		file := strings.TrimPrefix(name, root+"/")
		if !expected[file] || !d.Type().IsRegular() {
			return fmt.Errorf("unexpected binary %q", file)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() < 0 || info.Size() > remaining {
			return fmt.Errorf("%s exceeds binary size limit", file)
		}
		remaining -= info.Size()
		content, err := fs.ReadFile(catalog, name)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(content)) != receipt.Hashes[file] {
			return fmt.Errorf("%s checksum mismatch", file)
		}
		if err := validateExecutable(content); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		delete(expected, file)
		switch file {
		case "bin/host":
			result.host = content
		case applications.FutrxAppBinary:
			result.futrxApp = content
		default:
			result.commands[path.Base(file)] = content
		}
		return nil
	})
	if err != nil {
		return programs{}, err
	}
	if len(expected) != 0 {
		return programs{}, fmt.Errorf("missing binary")
	}
	return result, nil
}

// validateExecutable accepts the publisher's static Linux executables only.
func validateExecutable(data []byte) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	machine := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[runtime.GOARCH]
	if machine == 0 || f.Machine != machine || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Type != elf.ET_EXEC {
		return fmt.Errorf("incompatible ELF for %s", runtime.GOARCH)
	}
	entry := false
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP || p.Type == elf.PT_DYNAMIC {
			return fmt.Errorf("expected static ELF")
		}
		if p.Type != elf.PT_LOAD {
			continue
		}
		if p.Off > uint64(len(data)) || p.Filesz > uint64(len(data))-p.Off {
			return fmt.Errorf("truncated ELF segment")
		}
		if p.Flags&elf.PF_X != 0 && f.Entry >= p.Vaddr && f.Entry-p.Vaddr < p.Filesz {
			entry = true
		}
	}
	if !entry {
		return fmt.Errorf("missing executable entry point")
	}
	return nil
}

// installPrograms checks the target before any app script runs, installs
// commands where source builds put them and replaces the same build marker.
func installPrograms(id, version string, commands []string, preinstall, script []byte) []byte {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	var out strings.Builder
	out.WriteString("set -euo pipefail\n")
	fmt.Fprintf(&out, "[ \"$(uname -m)\" = %s ] || { echo 'Incompatible application architecture' >&2; exit 1; }\n", shellQuote(arch))
	out.Write(withPreinstall(preinstall, nil))
	fmt.Fprintf(&out, "export APP_BUILD_VERSION=%s\n", shellQuote(version))
	for _, cmd := range commands {
		writeContainerCommand(&out, id, cmd, `"$APP_PACKAGE_DIR"/`+shellQuote(path.Join(applications.InfraPayloadRoot, cmd)))
	}
	fmt.Fprintf(&out, "mkdir -p %s\nprintf '%%s\\n' \"$APP_BUILD_VERSION\" >%s\n", shellQuote(applications.ContainerBuildMarkerDir), shellQuote(path.Join(applications.ContainerBuildMarkerDir, id+".build")))
	out.Write(script)
	return []byte(out.String())
}
