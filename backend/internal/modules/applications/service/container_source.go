package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// containerSource holds a reproducible installation payload and the digest of
// its input files. Production packs verified commands. Development tools can
// pack Go sources for a container build.
type containerSource struct {
	payload []byte
	digest  string
	// commands lists executable names. Development builds also support a
	// single root program with no cmd/ subdirectories.
	commands []string
}

// packContainerSource creates the development build payload from
// backend/container/. Sorted paths and fixed modes keep the archive stable for
// unchanged inputs.
func packContainerSource(fsys fs.FS, root, applicationID string) (*containerSource, error) {
	dir := path.Join(root, applications.BackendDir, applications.BackendContainerDir)
	info, err := fs.Stat(fsys, dir)
	if err != nil || !info.IsDir() {
		return nil, nil
	}

	files, err := collectContainerFiles(fsys, dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s exists but carries no source", dir)
	}

	// Use the author’s go.mod when present and synthesize one for a standalone
	// source tree otherwise.
	if _, ok := files["go.mod"]; !ok {
		files["go.mod"] = []byte(fmt.Sprintf(
			"module futrx.local/catalog/applications/%s/backend/container\n\ngo %s\n",
			applicationID, applications.ContainerGoVersion))
	}

	return packContainerFiles(files, dir, false)
}

// packContainerFiles stages source or ready-to-install commands using the same
// deterministic payload framing and size limits.
func packContainerFiles(files map[string][]byte, dir string, precompiled bool) (*containerSource, error) {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	digest := sha256.New()
	var archive bytes.Buffer
	level := gzip.BestCompression
	commands := containerCommands(names)
	if precompiled {
		level = gzip.BestSpeed
		commands = names
	}
	compressed, err := gzip.NewWriterLevel(&archive, level)
	if err != nil {
		return nil, err
	}
	writer := tar.NewWriter(compressed)
	for _, name := range names {
		contents := files[name]
		// Length-prefixed framing, so that no combination of names and contents
		// can be rearranged into the same digest.
		writeDigestChunk(digest, name)
		writeDigestChunk(digest, string(contents))
		header := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     path.Join(applications.InfraPayloadRoot, name),
			Size:     int64(len(contents)),
			Mode:     0o644,
			Format:   tar.FormatUSTAR,
		}
		if err := writer.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := writer.Write(contents); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if err := compressed.Close(); err != nil {
		return nil, err
	}

	payload := archive.Bytes()
	if len(payload) > applications.MaxInfraPayloadBytes {
		return nil, fmt.Errorf("%s exceeds %d MiB packed", dir, applications.MaxInfraPayloadBytes>>20)
	}
	if err := validateInfraPayload(payload); err != nil {
		return nil, err
	}
	return &containerSource{
		payload:  payload,
		digest:   hex.EncodeToString(digest.Sum(nil)),
		commands: commands,
	}, nil
}

// collectContainerFiles reads every regular file under dir, keyed by its path
// relative to dir. Directories are not carried: tar extraction creates them, and
// leaving them out keeps the archive a pure function of the file contents.
func collectContainerFiles(fsys fs.FS, dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	total := 0
	err := fs.WalkDir(fsys, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		base := path.Base(name)
		// Skip what the Go tool itself ignores, so the archive holds what a
		// build would actually read.
		if entry.IsDir() {
			if name != dir && (strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_")) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || strings.HasPrefix(base, ".") {
			return nil
		}
		contents, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		total += len(contents)
		if total > applications.MaxInfraPayloadExpandedBytes {
			return fmt.Errorf("%s exceeds %d MiB of source", dir, applications.MaxInfraPayloadExpandedBytes>>20)
		}
		files[strings.TrimPrefix(name, dir+"/")] = contents
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// containerCommands reports the cmd/<name> directories to build. Naming a binary
// after its directory is the ordinary Go convention, so an application states
// what it installs by where it puts main() and declares nothing.
func containerCommands(names []string) []string {
	seen := map[string]bool{}
	var commands []string
	for _, name := range names {
		rest, ok := strings.CutPrefix(name, "cmd/")
		if !ok {
			continue
		}
		command, _, ok := strings.Cut(rest, "/")
		if !ok || command == "" || seen[command] {
			continue
		}
		seen[command] = true
		commands = append(commands, command)
	}
	return commands
}

// writeDigestChunk writes value to into with a length prefix.
func writeDigestChunk(into io.Writer, value string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	into.Write(length[:])
	io.WriteString(into, value)
}
