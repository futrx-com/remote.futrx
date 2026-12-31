// Package httpapi turns web requests into calls to the modules, and their answers into JSON.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"app/internal/core/problem"
)

const maxBody = 1 << 20

// Handler answers with something to send as JSON, or an error.
type Handler func(r *http.Request) (any, error)

// Routes collects the addresses of all modules.
type Routes struct {
	mux  *http.ServeMux
	live connections
}

// NewRoutes makes an empty set.
func NewRoutes() *Routes { return &Routes{mux: http.NewServeMux()} }

// Get reads. Phones keep the last answer to show it without a connection; see Private.
func (rt *Routes) Get(path string, handler Handler) { rt.handle("GET "+path, "no-cache", handler) }

// Private reads something phones must not keep.
func (rt *Routes) Private(path string, handler Handler) { rt.handle("GET "+path, "no-store", handler) }

// Post creates or does something.
func (rt *Routes) Post(path string, handler Handler) { rt.handle("POST "+path, "no-store", handler) }

// Put changes something.
func (rt *Routes) Put(path string, handler Handler) { rt.handle("PUT "+path, "no-store", handler) }

// Delete removes something.
func (rt *Routes) Delete(path string, handler Handler) {
	rt.handle("DELETE "+path, "no-store", handler)
}

// Raw is for files and anything else that is not JSON. The pattern starts with the method.
func (rt *Routes) Raw(pattern string, handler func(w http.ResponseWriter, r *http.Request) error) {
	rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if err := handler(w, r); err != nil {
			fail(w, r, err)
		}
	})
}

func (rt *Routes) handle(pattern, cache string, handler Handler) {
	rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		answer, err := handler(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", cache)
		send(w, http.StatusOK, answer)
	})
}

// Read fills target from the JSON that was sent, and refuses fields it does not know.
func Read(r *http.Request, target any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return problem.Invalid("The app sent this in a form the server doesn't know.")
	}
	return decode(r.Body, target)
}

func decode(from io.Reader, target any) error {
	decoder := json.NewDecoder(from)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return problem.Invalid("That is too much to save at once.")
		}
		return problem.Invalid("The app sent something the server couldn't read. Reload it and try again.")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return problem.Invalid("The app sent something the server couldn't read. Reload it and try again.")
	}
	return nil
}

// Send answers a Raw address with JSON.
func Send(w http.ResponseWriter, answer any) {
	w.Header().Set("Cache-Control", "no-store")
	send(w, http.StatusOK, answer)
}

func send(w http.ResponseWriter, status int, answer any) {
	if answer == nil {
		answer = struct{}{}
	}
	text, err := json.Marshal(answer)
	if err != nil {
		slog.Error("answer could not be written as JSON", "error", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(text)
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	known := &problem.Problem{Status: http.StatusInternalServerError, Code: "failed", Message: "Something went wrong. Try again."}
	if !errors.As(err, &known) {
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	send(w, known.Status, map[string]any{"error": shown(known)})
}

func shown(known *problem.Problem) map[string]string {
	return map[string]string{"code": known.Code, "message": known.Message}
}
