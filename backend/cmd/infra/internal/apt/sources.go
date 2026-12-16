package apt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// SourceView is a temporary copy of the host's APT sources without Caddy's
// stable Cloudsmith repository. Unrelated repositories, comments, source
// options and Signed-By fields are copied unchanged, and the host's files are
// only read.
type SourceView struct {
	// Dir holds sources.list and sources.list.d.
	Dir string
	// Removed reports that at least one Caddy source was left out.
	Removed bool
}

// NewSourceView builds the view from the source paths apt-config reports,
// which may differ from /etc/apt on some hosts. Close removes it.
func NewSourceView(ctx context.Context, r host.Runner) (SourceView, error) {
	out, err := r.Output(ctx, host.Cmd("apt-config", "shell", "source_list", "Dir::Etc::sourcelist/f", "source_parts", "Dir::Etc::sourceparts/d"))
	if err != nil {
		return SourceView{}, err
	}
	paths := parseShellAssignments(out)
	dir, err := os.MkdirTemp("", "remote-apt-sources.")
	if err != nil {
		return SourceView{}, err
	}
	view := SourceView{Dir: dir}
	if err := view.fill(paths["source_list"], paths["source_parts"]); err != nil {
		view.Close()
		return SourceView{}, err
	}
	return view, nil
}

// Options are the apt-get options that read the view instead of the host's
// sources.
func (v SourceView) Options() []string {
	return []string{
		"-o", "Dir::Etc::sourcelist=" + v.listPath(),
		"-o", "Dir::Etc::sourceparts=" + v.partsDir(),
	}
}

// Close removes the view.
func (v SourceView) Close() error {
	return os.RemoveAll(v.Dir)
}

// fill copies the filtered sources.list and every .list then .sources file
// of the parts directory into the view.
func (v *SourceView) fill(sourceList, sourceParts string) error {
	if err := os.MkdirAll(v.partsDir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(v.listPath(), nil, 0o644); err != nil {
		return err
	}
	if info, err := os.Stat(sourceList); err == nil && info.Mode().IsRegular() {
		if err := v.copy(sourceList, v.listPath(), listFormat); err != nil {
			return err
		}
	}
	if info, err := os.Stat(sourceParts); err != nil || !info.IsDir() {
		return nil
	}
	for _, format := range []string{listFormat, deb822Format} {
		files, err := filepath.Glob(filepath.Join(sourceParts, "*."+format))
		if err != nil {
			return err
		}
		sort.Strings(files)
		for _, file := range files {
			if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
				continue
			}
			if err := v.copy(file, filepath.Join(v.partsDir(), filepath.Base(file)), format); err != nil {
				return err
			}
		}
	}
	return nil
}

// copy writes the filtered source file to target.
func (v *SourceView) copy(source, target, format string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	filtered, removed, err := filterSources(string(data), format)
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	v.Removed = v.Removed || removed
	return os.WriteFile(target, []byte(filtered), 0o644)
}

// listPath is the view's sources.list.
func (v SourceView) listPath() string {
	return filepath.Join(v.Dir, "sources.list")
}

// partsDir is the view's sources.list.d.
func (v SourceView) partsDir() string {
	return filepath.Join(v.Dir, "sources.list.d")
}

// errUnterminatedQuote means apt-config printed a malformed assignment.
var errUnterminatedQuote = errors.New("unterminated quote")

// parseShellAssignments reads `apt-config shell` output: name=value lines
// whose values are shell words, single-quoted, double-quoted or
// backslash-escaped.
func parseShellAssignments(out string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		name, word, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || name == "" {
			continue
		}
		if value, err := unquoteWord(word); err == nil {
			values[name] = value
		}
	}
	return values
}

// unquoteWord removes shell quoting from one word.
func unquoteWord(word string) (string, error) {
	var value strings.Builder
	for i := 0; i < len(word); i++ {
		switch c := word[i]; c {
		case '\'':
			end := strings.IndexByte(word[i+1:], '\'')
			if end < 0 {
				return "", errUnterminatedQuote
			}
			value.WriteString(word[i+1 : i+1+end])
			i += end + 1
		case '"':
			i++
			for ; i < len(word) && word[i] != '"'; i++ {
				if word[i] == '\\' && i+1 < len(word) {
					i++
				}
				value.WriteByte(word[i])
			}
			if i >= len(word) {
				return "", errUnterminatedQuote
			}
		case '\\':
			if i+1 < len(word) {
				i++
				value.WriteByte(word[i])
			}
		default:
			value.WriteByte(c)
		}
	}
	return value.String(), nil
}
