package transport

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"path"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// uiRoutes serves the browser-side extensions installed applications ship:
// which ones the caller should load, and their assets.
type uiRoutes struct {
	service *service.Service
}

// serveExtensions lists the running extensions the caller should load: the
// global ones and those of the projects they can see.
func (u *uiRoutes) serveExtensions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	if u.service == nil {
		coretransport.SendJSON(w, http.StatusOK, []service.UIExtension{})
		return
	}
	extensions, err := u.service.VisibleUIExtensions(r.Context(), caller)
	if err != nil {
		sendAppError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, extensions)
}

// serveAsset serves one file of an application's ui/ directory:
// catalog/<applicationID>/ui/<path>.
func (u *uiRoutes) serveAsset(w http.ResponseWriter, r *http.Request, rest string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if _, ok := coretransport.RequireCaller(w, r); !ok {
		return
	}
	if u.service == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return
	}
	applicationID, assetPath, ok := strings.Cut(rest, "/ui/")
	if !ok || strings.TrimSpace(applicationID) == "" {
		coretransport.SendErr(w, http.StatusNotFound, "asset not found")
		return
	}
	data, ok := u.service.UIAsset(applicationID, assetPath)
	if !ok {
		coretransport.SendErr(w, http.StatusNotFound, "asset not found")
		return
	}
	// Extension assets are compiled into the binary, so their content changes
	// only when the server does — but nothing about a URL says so. A timed
	// cache would therefore serve a stale extension for its whole lifetime
	// after a rebuild, which for an ES module the SPA imports means an author
	// editing ui/ sees their old code and no way to tell. Revalidating against
	// a content ETag keeps the cache and makes a rebuild visible on reload;
	// the cost is a conditional request that answers 304 from memory.
	etag := uiAssetETag(data)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", uiAssetContentType(assetPath))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

// uiAssetETag is a strong validator over the asset's bytes.
func uiAssetETag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// etagMatches implements If-None-Match for a single strong validator: a
// comma-separated candidate list, "*", and weak-prefixed tags all count.
func etagMatches(header, etag string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == etag {
			return true
		}
	}
	return false
}

// uiAssetContentType is the content type of an asset by its extension.
// Unknown extensions remain non-executable instead of relying on sniffing.
func uiAssetContentType(assetPath string) string {
	switch strings.ToLower(path.Ext(assetPath)) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".woff2":
		return "font/woff2"
	default:
		return "application/octet-stream"
	}
}
