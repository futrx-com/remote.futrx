package httpapi

import (
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The build already made small versions of every file, so nothing is compressed while the app runs.
var smaller = []struct{ encoding, ending string }{{"br", ".br"}, {"gzip", ".gz"}}

type static struct{ dist string }

func newStatic(dist string) http.Handler {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
	mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	mime.AddExtensionType(".wasm", "application/wasm")
	return static{dist}
}

func (s static) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Not allowed.", http.StatusMethodNotAllowed)
		return
	}
	name := path.Clean("/" + r.URL.Path)
	file := filepath.Join(s.dist, filepath.FromSlash(name))
	info, err := os.Stat(file)
	if name == "/" || err != nil || info.IsDir() {
		// A missing file is missing. Any other address is a screen, which the app itself opens.
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		name, file = "/index.html", filepath.Join(s.dist, "index.html")
	}
	header := w.Header()
	header.Set("Cache-Control", "no-cache")
	if strings.HasPrefix(name, "/assets/") || strings.HasPrefix(name, "/icons/") || strings.HasPrefix(name, "/launch/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable") // Their names change with their content.
	}
	if kind := mime.TypeByExtension(path.Ext(name)); kind != "" {
		header.Set("Content-Type", kind)
	}
	header.Set("Vary", "Accept-Encoding")
	for _, option := range smaller {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), option.encoding) {
			continue
		}
		if _, err := os.Stat(file + option.ending); err == nil {
			header.Set("Content-Encoding", option.encoding)
			file += option.ending
			break
		}
	}
	content, err := os.Open(file)
	if err != nil {
		http.Error(w, "The screens are not built yet. Run ./app build.", http.StatusServiceUnavailable)
		return
	}
	defer content.Close()
	info, err = content.Stat()
	if err != nil {
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, name, info.ModTime(), content)
}
