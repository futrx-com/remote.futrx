package transport

import (
	"net/http"
	"time"
)

// NewServer returns the HTTP server for handler on addr. It bounds how long
// a client may take to send request headers, and sets no write timeout,
// because WebSockets stay open.
func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// No write timeout: long-lived WebSockets.
	}
}
