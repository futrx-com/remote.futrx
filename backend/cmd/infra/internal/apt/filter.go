package apt

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	// listFormat is the one-line sources.list format.
	listFormat = "list"
	// deb822Format is the stanza-based .sources format.
	deb822Format = "sources"
)

var (
	// caddyURI matches the URI of Caddy's stable Cloudsmith repository.
	caddyURI = regexp.MustCompile(`^https?://dl[.]cloudsmith[.]io/public/caddy/stable/deb/debian/?$`)
	// listEntry matches an active one-line source entry.
	listEntry = regexp.MustCompile(`^\s*deb(-src)?\s`)
	// uriField matches a deb822 URIs field, case-insensitively.
	uriField = regexp.MustCompile(`(?i)^uris\s*:`)
	// commentLine matches a deb822 comment line.
	commentLine = regexp.MustCompile(`^[ \t]*#`)
)

// filterSources removes Caddy's repository from one source file in format
// and reports whether it removed anything. Everything else is kept.
func filterSources(content, format string) (string, bool, error) {
	switch format {
	case listFormat:
		filtered, removed := filterList(content)
		return filtered, removed, nil
	case deb822Format:
		filtered, removed := filterDeb822(content)
		return filtered, removed, nil
	}
	return "", false, fmt.Errorf("unknown APT source format %q", format)
}

// filterList drops one-line entries (deb or deb-src, with or without
// [options]) whose URI is Caddy's repository.
func filterList(content string) (string, bool) {
	var kept []string
	removed := false
	for _, line := range splitLines(content) {
		if listEntry.MatchString(line) && caddyURI.MatchString(listURI(line)) {
			removed = true
			continue
		}
		kept = append(kept, line)
	}
	return joinLines(kept), removed
}

// listURI returns the URI of a one-line entry: the field after the type and
// after a bracketed option list.
func listURI(line string) string {
	fields := strings.Fields(line)
	index := 1
	if index < len(fields) && strings.HasPrefix(fields[index], "[") {
		for index < len(fields) && !strings.HasSuffix(fields[index], "]") {
			index++
		}
		index++
	}
	if index < len(fields) {
		return fields[index]
	}
	return ""
}

// filterDeb822 removes Caddy's URI from every stanza's URIs field. A stanza
// left without URIs is dropped; a field continued over several lines is
// rewritten on one line, keeping comments in it. Stanzas are separated by
// empty lines, and each is written followed by one.
func filterDeb822(content string) (string, bool) {
	var out strings.Builder
	removedAny := false
	for _, stanza := range stanzas(content) {
		filtered, removed, keep := filterStanza(stanza)
		removedAny = removedAny || removed
		if keep {
			out.WriteString(strings.Join(filtered, "\n"))
			out.WriteString("\n\n")
		}
	}
	return out.String(), removedAny
}

// filterStanza removes Caddy's URI from one stanza's lines. keep is false
// when no URI remains.
func filterStanza(lines []string) ([]string, bool, bool) {
	start, end, open := -1, -1, false
	var uris []string
	for i, line := range lines {
		switch {
		case commentLine.MatchString(line):
			continue
		case uriField.MatchString(line):
			start, end, open = i, i, true
			_, value, _ := strings.Cut(line, ":")
			uris = strings.Fields(value)
		case open && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")):
			end = i
			uris = append(uris, strings.Fields(line)...)
		default:
			open = false
		}
	}
	var remaining []string
	removed := false
	for _, uri := range uris {
		if caddyURI.MatchString(uri) {
			removed = true
		} else {
			remaining = append(remaining, uri)
		}
	}
	if !removed {
		return lines, false, true
	}
	if len(remaining) == 0 {
		return nil, true, false
	}
	var kept []string
	for i, line := range lines {
		switch {
		case i == start:
			kept = append(kept, "URIs: "+strings.Join(remaining, " "))
		case i > start && i <= end && !commentLine.MatchString(line):
			continue
		default:
			kept = append(kept, line)
		}
	}
	return kept, true, true
}

// stanzas splits deb822 content into stanzas at empty lines.
func stanzas(content string) [][]string {
	var all [][]string
	var current []string
	for _, line := range splitLines(content) {
		if line == "" {
			if len(current) > 0 {
				all = append(all, current)
				current = nil
			}
			continue
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		all = append(all, current)
	}
	return all
}

// splitLines splits content into lines without their newlines.
func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

// joinLines joins lines, each followed by a newline.
func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}
