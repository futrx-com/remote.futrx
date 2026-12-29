package vault

import (
	"net/url"
	"strings"
)

// CheckPath refuses an escaped path with a part that some sites resolve to a
// parent folder, however often it is escaped. Such a request could leave the
// site of its secret, which may be one folder of a host.
func CheckPath(escaped string) error {
	for _, part := range strings.Split(escaped, "/") {
		text, err := url.PathUnescape(part)
		if err != nil {
			return ErrInvalidRequest
		}
		for round := 0; ; round++ {
			if changesFolder(text) || round > 4 {
				return ErrInvalidRequest
			}
			next, err := url.PathUnescape(text)
			if err != nil || next == text {
				break
			}
			text = next
		}
	}
	return nil
}

// IsGitRequest reports whether a request belongs to cloning, pulling or
// pushing. Each starts by asking /info/refs for its service and continues with
// a POST to the endpoint of the same name.
func IsGitRequest(method, path, rawQuery string) bool {
	service := ""
	switch method {
	case "GET":
		if query, err := url.ParseQuery(rawQuery); err == nil && strings.HasSuffix(path, "/info/refs") {
			service = query.Get("service")
		}
	case "POST":
		service = path[strings.LastIndex(path, "/")+1:]
	}
	return service == GitUploadPack || service == GitReceivePack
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
