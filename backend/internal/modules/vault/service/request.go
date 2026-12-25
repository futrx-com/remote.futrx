package service

import (
	"encoding/base64"
	"io"
	"net/textproto"
	"net/url"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// Request is what an agent sent to a secret's gateway address.
type Request struct {
	Method string
	// Path is the escaped path below the address, starting with a slash or
	// empty.
	Path     string
	RawQuery string
	Header   textproto.MIMEHeader
	Body     io.ReadCloser
	// ContentLength is the body's length, or -1 when it is not known.
	ContentLength int64
	// ClientIP is the address the request came to this server from.
	ClientIP string
	// Interrupt ends a pending read of Body. It is called when the request
	// must end before its answer, and may be nil.
	Interrupt func()
}

// Response is a site's answer. The reader of Body closes it.
type Response struct {
	Status int
	Header textproto.MIMEHeader
	Body   io.ReadCloser
}

// UpstreamRequest is the request sent to the site, with the value in place.
type UpstreamRequest struct {
	Method        string
	URL           *url.URL
	Header        textproto.MIMEHeader
	Body          io.ReadCloser
	ContentLength int64
}

// reads reports whether the request only reads, by its method.
func (r Request) reads() bool { return r.Method == "GET" || r.Method == "HEAD" }

// newUpstreamRequest builds the request to the site of secret, without the
// value.
func newUpstreamRequest(secret vault.Secret, request Request) (UpstreamRequest, error) {
	if request.Path != "" && !strings.HasPrefix(request.Path, "/") || strings.Contains(request.RawQuery, "#") {
		return UpstreamRequest{}, vault.ErrInvalidRequest
	}
	// Servers that ignore the body of a GET would read it as the next request
	// on the connection, which another secret's request may share.
	if request.reads() && request.ContentLength != 0 {
		return UpstreamRequest{}, vault.ErrInvalidRequest
	}
	target, err := url.Parse(secret.BaseURL + request.Path)
	if err != nil {
		return UpstreamRequest{}, vault.ErrInvalidRequest
	}
	target.RawQuery = request.RawQuery
	header := passedOn(request.Header)
	for name := range header {
		if refusedHeader(name) {
			delete(header, name)
		}
	}
	return UpstreamRequest{
		Method: request.Method, URL: target, Header: header,
		Body: request.Body, ContentLength: request.ContentLength,
	}, nil
}

// refusedHeader reports whether an agent's header stays behind: what describes
// its connection to Remote, what could change the method or path the rules
// were checked for, and what asks for an answer that cannot be searched for
// the value, compressed or cut in pieces. Some servers take an underscore in
// a name for a dash, so names with one stay behind as well.
func refusedHeader(name string) bool {
	switch name {
	case "Accept-Encoding", "Cookie", "Expect", "Forwarded", "Host", "If-Range", "Origin", "Range", "Referer", "Via",
		"X-Method-Override", "X-Real-Ip":
		return true
	}
	for _, prefix := range []string{"Sec-", "X-Envoy-", "X-Forwarded-", "X-Http-", "X-Original-", "X-Rewrite-"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return strings.Contains(name, "_")
}

// passedOn returns a copy of header without the connection's own headers,
// including those its Connection header names.
func passedOn(header textproto.MIMEHeader) textproto.MIMEHeader {
	out := make(textproto.MIMEHeader, len(header))
	for name, values := range header {
		out[textproto.CanonicalMIMEHeaderKey(name)] = append([]string(nil), values...)
	}
	for _, list := range out["Connection"] {
		for _, name := range strings.Split(list, ",") {
			out.Del(strings.TrimSpace(name))
		}
	}
	for _, name := range connectionHeaders() {
		out.Del(name)
	}
	return out
}

// connectionHeaders returns the headers that describe one connection and are
// never passed on.
func connectionHeaders() []string {
	return []string{
		"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade",
	}
}

// authenticate puts value where the site expects it. A request that already
// carries a login of its own keeps it: some sites hand out short-lived
// tokens for follow-up requests, and those must arrive unchanged.
func (r *UpstreamRequest) authenticate(secret vault.Secret, value string) {
	placeholder := secret.Placeholder()
	switch secret.Auth.Type {
	case vault.AuthBearer:
		r.setHeader("Authorization", placeholder, "Bearer "+value)
	case vault.AuthBasic:
		r.setHeader("Authorization", placeholder, "Basic "+basicCredentials(secret, value))
	case vault.AuthHeader:
		r.setHeader(secret.Auth.Name, placeholder, value)
	case vault.AuthQuery:
		r.setParameter(secret.Auth.Name, placeholder, value)
	}
}

// setHeader sets a header that is absent or holds the placeholder, as it is
// or inside Basic credentials.
func (r *UpstreamRequest) setHeader(name, placeholder, value string) {
	for _, current := range r.Header.Values(name) {
		if strings.Contains(current, placeholder) {
			continue
		}
		scheme, encoded, _ := strings.Cut(current, " ")
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if !strings.EqualFold(scheme, "Basic") || err != nil || !strings.Contains(string(decoded), placeholder) {
			return
		}
	}
	r.Header.Set(name, value)
}

// setParameter sets a URL parameter that is absent or holds the placeholder,
// leaving the rest of the query exactly as it was sent.
func (r *UpstreamRequest) setParameter(name, placeholder, value string) {
	var kept []string
	for _, pair := range strings.Split(r.URL.RawQuery, "&") {
		rawName, rawValue, _ := strings.Cut(pair, "=")
		if decoded, err := url.QueryUnescape(rawName); err == nil && decoded == name {
			if current, _ := url.QueryUnescape(rawValue); current != "" && current != placeholder {
				return
			}
			continue
		}
		if pair != "" {
			kept = append(kept, pair)
		}
	}
	r.URL.RawQuery = strings.Join(append(kept, url.QueryEscape(name)+"="+url.QueryEscape(value)), "&")
}

// basicCredentials encodes the username and value as Basic login does.
func basicCredentials(secret vault.Secret, value string) string {
	return base64.StdEncoding.EncodeToString([]byte(secret.Auth.Name + ":" + value))
}

// forAgent prepares a site's answer for the agent. It leaves out headers
// that would act on Remote's own address in a browser, removes the value
// from the rest, and points links back to the same site at the gateway.
func (r Response) forAgent(redactor *redactor, secret vault.Secret, requested *url.URL, address string) (Response, error) {
	// 206 is a part of an answer, and 1xx is not a final one.
	if encoding := r.Header.Get("Content-Encoding"); r.Status == 206 || encoding != "" && !strings.EqualFold(encoding, "identity") {
		return Response{}, vault.ErrUncheckable
	}
	if r.Status < 200 || r.Status > 599 {
		return Response{}, vault.ErrUpstream
	}
	header := passedOn(r.Header)
	for name := range header {
		if strings.HasPrefix(name, "Access-Control-") || strings.HasPrefix(name, "Cross-Origin-") ||
			strings.HasPrefix(name, "Content-Security-Policy") {
			delete(header, name)
		}
	}
	for _, name := range [...]string{
		"Alt-Svc", "Clear-Site-Data", "Content-Length", "Nel", "Origin-Agent-Cluster", "Refresh", "Report-To",
		"Reporting-Endpoints", "Service-Worker-Allowed", "Set-Cookie", "Strict-Transport-Security", "X-Frame-Options",
	} {
		delete(header, name)
	}
	// Only an address that is at the site itself: elsewhere the grant in the
	// gateway's address would leave with the next request.
	if location, err := requested.Parse(header.Get("Location")); err == nil && header.Get("Location") != "" {
		target := location.String()
		if rest, ok := strings.CutPrefix(target, secret.BaseURL+"/"); ok {
			target = address + "/" + rest
		}
		header.Set("Location", target)
	}
	for i, link := range header["Link"] {
		header["Link"][i] = strings.ReplaceAll(link, "<"+secret.BaseURL+"/", "<"+address+"/")
	}
	for _, values := range header {
		for i := range values {
			values[i] = redactor.text(values[i])
		}
	}
	return Response{Status: r.Status, Header: header, Body: redactor.reader(r.Body)}, nil
}
