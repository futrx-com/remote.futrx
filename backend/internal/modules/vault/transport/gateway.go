package transport

import (
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// Gateway serves the addresses agents send their requests to. The address
// itself is the login, so these routes are outside the session middleware.
type Gateway struct {
	vault *service.Service
}

// NewGateway returns the gateway over vault.
func NewGateway(vault *service.Service) *Gateway {
	return &Gateway{vault: vault}
}

// RegisterRoutes mounts the gateway on mux.
func (g *Gateway) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(vault.GatewayRoute, g.handle)
}

// handle passes one request to the site and streams the answer back.
func (g *Gateway) handle(w http.ResponseWriter, r *http.Request) {
	// What a site answers must never run as a page of Remote, whose address
	// this is, so browsers are refused and the answer is sandboxed as well.
	isolate(w.Header())
	// Node.js sends Sec-Fetch-Mode as well, so that one says nothing.
	if r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("Sec-Fetch-Dest") != "" {
		coretransport.SendErr(w, http.StatusForbidden, "Remote: this address is for agents, not browsers")
		return
	}
	if g.vault == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, vault.ErrUnavailable.Error())
		return
	}
	token, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), vault.GatewayRoute), "/")
	key, path, below := strings.Cut(rest, "/")
	if below {
		path = "/" + path
	}
	if !below && r.Method == http.MethodGet && r.Header.Get("Upgrade") == "remote-vault" && r.ContentLength == 0 && r.Header.Get("Origin") == "" {
		err := g.vault.Stream(r.Context(), token, key, clientIP(r), func() (net.Conn, error) {
			conn, rw, err := http.NewResponseController(w).Hijack()
			if err != nil {
				return nil, err
			}
			_ = conn.SetDeadline(time.Time{})
			_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: remote-vault\r\n\r\n")
			if err := rw.Flush(); err != nil {
				_ = conn.Close()
			}
			return conn, nil
		})
		if err != nil {
			g.sendError(w, err)
		}
		return
	}
	response, err := g.vault.Forward(r.Context(), token, key, service.Request{
		Method: r.Method, Path: path, RawQuery: r.URL.RawQuery, Header: textproto.MIMEHeader(r.Header),
		Body: r.Body, ContentLength: r.ContentLength, ClientIP: clientIP(r),
		Interrupt: func() { _ = http.NewResponseController(w).SetReadDeadline(time.Now()) },
	})
	if err != nil {
		g.sendError(w, err)
		return
	}
	defer response.Body.Close()
	for name, values := range response.Header {
		w.Header()[name] = values
	}
	isolate(w.Header())
	w.WriteHeader(response.Status)
	if err := stream(w, response.Body); err != nil {
		// The status is already sent. Breaking the connection is the only way
		// left to tell the client that the answer is incomplete.
		panic(http.ErrAbortHandler)
	}
}

// sendError answers a request that was not passed on or got no answer.
func (g *Gateway) sendError(w http.ResponseWriter, err error) {
	status := http.StatusForbidden
	switch {
	case errors.Is(err, vault.ErrInvalidAddress):
		status = http.StatusUnauthorized
	case errors.Is(err, vault.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, vault.ErrInvalidRequest), errors.Is(err, vault.ErrPlacement), errors.Is(err, vault.ErrOtherSite),
		errors.Is(err, vault.ErrLatePlaceholder):
		status = http.StatusBadRequest
	case errors.Is(err, vault.ErrMethod):
		status = http.StatusMethodNotAllowed
	case errors.Is(err, vault.ErrTooManyChanges):
		status = http.StatusTooManyRequests
	case errors.Is(err, vault.ErrUpstream), errors.Is(err, vault.ErrUncheckable):
		status = http.StatusBadGateway
	case errors.Is(err, vault.ErrUnreadable), errors.Is(err, vault.ErrChanged):
		status = http.StatusConflict
	case errors.Is(err, vault.ErrBlockedAddress):
	default:
		log.Printf("vault: gateway request failed: %v", err)
		coretransport.SendErr(w, http.StatusInternalServerError, "secret request failed")
		return
	}
	coretransport.SendErr(w, status, "Remote: "+err.Error())
}

// isolate keeps a browser from running, guessing the type of, or storing an
// answer.
func isolate(header http.Header) {
	header.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "no-store")
}

// stream copies body to w, sending each piece as it arrives.
func stream(w http.ResponseWriter, body io.Reader) error {
	flusher := http.NewResponseController(w)
	buffer := make([]byte, 32<<10)
	for {
		n, err := body.Read(buffer)
		if n > 0 {
			if _, err := w.Write(buffer[:n]); err != nil {
				return err
			}
			_ = flusher.Flush()
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// clientIP returns the address the request reached this server from: the
// last one in X-Forwarded-For, which Caddy adds itself, or the connection's
// own when there is no proxy in front.
func clientIP(r *http.Request) string {
	if forwarded := r.Header.Values("X-Forwarded-For"); len(forwarded) > 0 {
		hops := strings.Split(forwarded[len(forwarded)-1], ",")
		return strings.TrimSpace(hops[len(hops)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
