package vault

import (
	"fmt"
	"net/url"
	"strings"
)

// Rule allows requests: a method, and a path relative to the site. In the
// path, * stands for any text within one part and a final ** for the rest.
type Rule struct {
	method string
	parts  []string
}

// RequestPath is a request's path at the site, checked for the tricks that
// make a site read it as a different path than the rules did.
type RequestPath struct {
	parts []string
}

// ParseRule reads a rule such as "GET /v1/servers/*" or "PUSH /owner/repo".
func ParseRule(text string) (Rule, error) {
	fields := strings.Fields(text)
	if len(fields) != 2 {
		return Rule{}, fmt.Errorf("%w %q: write a method and a path, such as GET /v1/**", ErrInvalidRule, text)
	}
	rule := Rule{method: strings.ToUpper(fields[0])}
	switch rule.method {
	case MethodAny, MethodFetch, MethodPush, "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
	default:
		return Rule{}, fmt.Errorf("%w %q: unknown method", ErrInvalidRule, text)
	}
	path := fields[1]
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#%\\") {
		return Rule{}, fmt.Errorf("%w %q: the path must start with / and have no ?, #, %% or \\", ErrInvalidRule, text)
	}
	rule.parts = strings.Split(path[1:], "/")
	for i, part := range rule.parts {
		if strings.Contains(part, "**") && (part != "**" || i != len(rule.parts)-1) {
			return Rule{}, fmt.Errorf("%w %q: ** may only be the last part", ErrInvalidRule, text)
		}
		if part == "." || part == ".." {
			return Rule{}, fmt.Errorf("%w %q: the path may not contain . or ..", ErrInvalidRule, text)
		}
	}
	if rule.git() {
		last := len(rule.parts) - 1
		rule.parts[last] = strings.TrimSuffix(rule.parts[last], ".git")
		if rule.parts[last] == "" {
			return Rule{}, fmt.Errorf("%w %q: name the repository, such as /owner/repo", ErrInvalidRule, text)
		}
	}
	return rule, nil
}

// ParseRequestPath splits an escaped path into its parts. It refuses parts
// that some sites resolve to a parent folder, however often they are escaped.
func ParseRequestPath(escaped string) (RequestPath, error) {
	var parsed RequestPath
	for _, raw := range strings.Split(strings.TrimPrefix(escaped, "/"), "/") {
		part, err := url.PathUnescape(raw)
		if err != nil {
			return RequestPath{}, ErrInvalidRequest
		}
		for text, round := part, 0; ; round++ {
			if changesFolder(text) || round > 4 {
				return RequestPath{}, ErrInvalidRequest
			}
			next, err := url.PathUnescape(text)
			if err != nil || next == text {
				break
			}
			text = next
		}
		parsed.parts = append(parsed.parts, part)
	}
	return parsed, nil
}

// String writes the rule as ParseRule reads it.
func (r Rule) String() string {
	return r.method + " /" + strings.Join(r.parts, "/")
}

// Allows reports whether the rule covers a request with this method, path and
// raw query. Some sites take a method or path from the query instead of the
// request itself, so such a query needs the rule that allows everything.
func (r Rule) Allows(method string, path RequestPath, rawQuery string) bool {
	if r.git() {
		return r.allowsGit(method, path, rawQuery)
	}
	if !r.everything() && OverridesRequest(rawQuery) {
		return false
	}
	if r.method != MethodAny && r.method != method && (r.method != "GET" || method != "HEAD") {
		return false
	}
	return matchParts(r.parts, path.parts)
}

// IsGitRequest reports whether a request belongs to cloning, pulling or
// pushing, whatever the repository.
func IsGitRequest(method string, path RequestPath, rawQuery string) bool {
	return Rule{method: MethodPush, parts: []string{"**"}}.allowsGit(method, path, rawQuery)
}

// everything reports whether the rule allows every request.
func (r Rule) everything() bool { return r.String() == MethodAny+" /**" }

// git reports whether the rule is about a Git repository.
func (r Rule) git() bool {
	return r.method == MethodFetch || r.method == MethodPush
}

// allowsGit reports whether the request belongs to a Git operation the rule
// allows. Fetching and pushing each start by asking /info/refs for their
// service and continue with a POST to the endpoint of the same name.
func (r Rule) allowsGit(method string, path RequestPath, rawQuery string) bool {
	parts := path.parts
	service := ""
	switch {
	case method == "GET" && len(parts) > 2 && parts[len(parts)-2] == "info" && parts[len(parts)-1] == "refs":
		query, err := url.ParseQuery(rawQuery)
		if err != nil || len(query["service"]) != 1 {
			return false
		}
		service, parts = query.Get("service"), parts[:len(parts)-2]
	case method == "POST" && len(parts) > 1:
		service, parts = parts[len(parts)-1], parts[:len(parts)-1]
	default:
		return false
	}
	if service != GitUploadPack && (service != GitReceivePack || r.method != MethodPush) {
		return false
	}
	repository := append([]string(nil), parts...)
	last := len(repository) - 1
	repository[last] = strings.TrimSuffix(repository[last], ".git")
	return matchParts(r.parts, repository)
}

// matchParts reports whether the parts of a path fit those of a rule.
func matchParts(rule, path []string) bool {
	for i, pattern := range rule {
		if pattern == "**" {
			return true
		}
		if i >= len(path) || !matchPart(pattern, path[i]) {
			return false
		}
	}
	return len(rule) == len(path)
}

// matchPart reports whether part fits pattern, in which * stands for any
// text. A part with an escaped slash fits only **, because a site may read
// it as two parts.
func matchPart(pattern, part string) bool {
	if strings.ContainsAny(part, `/\`) {
		return false
	}
	pieces := strings.Split(pattern, "*")
	if len(pieces) == 1 {
		return pattern == part
	}
	if !strings.HasPrefix(part, pieces[0]) {
		return false
	}
	rest := part[len(pieces[0]):]
	for _, piece := range pieces[1 : len(pieces)-1] {
		at := strings.Index(rest, piece)
		if at < 0 {
			return false
		}
		rest = rest[at+len(piece):]
	}
	return strings.HasSuffix(rest, pieces[len(pieces)-1])
}

// changesFolder reports whether a site could take part for the current or
// parent folder: a dot segment, alone, between slashes of either kind, or
// followed by a parameter as in "..;x". Control characters are refused too.
func changesFolder(part string) bool {
	for _, piece := range strings.FieldsFunc(part, func(r rune) bool { return r == '/' || r == '\\' }) {
		name, _, _ := strings.Cut(piece, ";")
		if name = strings.TrimSpace(name); name == "." || name == ".." {
			return true
		}
	}
	return strings.ContainsFunc(part, func(r rune) bool { return r < ' ' || r == 0x7f })
}

// ParameterName returns the name of a query parameter as the least strict
// framework reads it: PHP takes dots, spaces and an open bracket in it for
// underscores. It is not ok when sites may disagree about where it ends.
func ParameterName(raw string) (name string, ok bool) {
	name, err := url.QueryUnescape(raw)
	if err != nil || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", false
	}
	name = strings.ToLower(strings.TrimLeft(name, " "))
	name = strings.NewReplacer(".", "_", " ", "_", "-", "_", "[", "_").Replace(name)
	// The rest of an array's name, as in _method[] or _method[a].
	return strings.TrimRight(name, "_]"), true
}

// OverridesRequest reports whether a query has a parameter that common
// frameworks read as the real method or path, or a name that they may read
// differently. Older servers separate parameters with semicolons too.
func OverridesRequest(rawQuery string) bool {
	for _, pair := range strings.FieldsFunc(rawQuery, func(r rune) bool { return r == '&' || r == ';' }) {
		raw, _, _ := strings.Cut(pair, "=")
		name, ok := ParameterName(raw)
		if !ok {
			return true
		}
		for _, override := range []string{"_method", "_httpmethod", "rest_route", "x_http_method", "x_http_method_override", "x_method_override"} {
			if name == override || strings.HasPrefix(name, override+"_") {
				return true
			}
		}
	}
	return false
}
