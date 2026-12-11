package transport

import (
	"io/fs"
	"net/http"
	"strings"
)

// IsWorkspaceShellRoute reports whether a path serves the public frontend document.
func IsWorkspaceShellRoute(path string) bool {
	if path == "/" {
		return true
	}
	workspacePath := strings.HasPrefix(path, "/chats/") || path == "/settings" || strings.HasPrefix(path, "/settings/")
	if rest, ok := strings.CutPrefix(path, "/projects/"); ok {
		id, tail, found := strings.Cut(rest, "/")
		workspacePath = workspacePath || (found && id != "" && (tail == "settings" || strings.HasPrefix(tail, "settings/")))
	}
	return workspacePath && !strings.Contains(path, ".")
}

// NewStaticHandler serves the built frontend in static. The app shell is
// served for every deep-linkable workspace route, so a refresh opens the same
// view, and each file gets the cache policy a deploy needs: hashed assets are
// immutable, while the shell, build.json, the service worker, and the manifest
// are always revalidated.
func NewStaticHandler(static fs.FS) http.Handler {
	files := http.FileServer(http.FS(static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && IsWorkspaceShellRoute(r.URL.Path) {
			w.Header().Set("Cache-Control", "no-cache")
			copyRequest := r.Clone(r.Context())
			copyURL := *r.URL
			copyURL.Path = "/"
			copyRequest.URL = &copyURL
			files.ServeHTTP(w, copyRequest)
			return
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case strings.HasSuffix(r.URL.Path, ".html"):
			w.Header().Set("Cache-Control", "no-cache")
		case r.URL.Path == "/build.json":
			// Open pages poll this to learn that a deploy replaced their
			// frontend; a cached copy would hide the new build from them.
			w.Header().Set("Cache-Control", "no-cache")
		case r.URL.Path == "/sw.js":
			// The service worker is the app's update mechanism; a cached copy
			// would keep an old one installed after a deploy.
			w.Header().Set("Cache-Control", "no-cache")
		case r.URL.Path == "/manifest.webmanifest":
			// Go's mime table has no entry for .webmanifest, and the file
			// server would otherwise sniff it as text/plain.
			w.Header().Set("Content-Type", "application/manifest+json")
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
