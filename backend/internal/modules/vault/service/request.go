package service

import (
	"bytes"
	"encoding/base64"
	"io"
	"maps"
	"net/textproto"
	"net/url"
	"slices"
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

// reads reports whether the request only reads.
func (r Request) reads() bool { return onlyReads(r.Method, r.RawQuery) }

// newUpstreamRequest builds the request to the site of secret, without the
// value.
func newUpstreamRequest(secret vault.Secret, request Request) (UpstreamRequest, error) {
	if request.Path != "" && !strings.HasPrefix(request.Path, "/") || strings.Contains(request.RawQuery, "#") {
		return UpstreamRequest{}, vault.ErrInvalidRequest
	}
	if err := vault.CheckPath(request.Path); err != nil {
		return UpstreamRequest{}, err
	}
	// Servers that ignore the body of a GET would read it as the next request
	// on the connection, which another secret's request may share.
	if (request.Method == "GET" || request.Method == "HEAD") && request.ContentLength != 0 {
		return UpstreamRequest{}, vault.ErrInvalidRequest
	}
	target, err := url.Parse(secret.BaseURL + request.Path)
	if err != nil {
		return UpstreamRequest{}, vault.ErrInvalidRequest
	}
	target.RawQuery = request.RawQuery
	fill := substitution{placeholder: secret.Placeholder()}
	header := passedOn(request.Header)
	maps.DeleteFunc(header, func(name string, values []string) bool {
		// A cookie could be Remote's own. One with the placeholder is a login
		// for the site.
		return refusedHeader(name) && (name != "Cookie" || !fill.inHeaders(values))
	})
	for name, values := range request.Header {
		if _, kept := header[textproto.CanonicalMIMEHeaderKey(name)]; !kept && fill.inHeaders(values) {
			return UpstreamRequest{}, vault.ErrPlacement
		}
	}
	return UpstreamRequest{
		Method: request.Method, URL: target, Header: header,
		Body: request.Body, ContentLength: request.ContentLength,
	}, nil
}

// onlyReads reports whether a request reads by its method, and has nothing in
// its query that a site may take for another one.
func onlyReads(method, rawQuery string) bool {
	return (method == "GET" || method == "HEAD") && !vault.OverridesRequest(rawQuery)
}

// refusedHeader reports whether an agent's header stays behind: what describes
// its connection to Remote, what could change the method or path that Remote
// checked and records, and what asks for an answer that cannot be searched for
// the value, compressed or cut in pieces. Some servers take an underscore in
// a name for a dash, so this does too.
func refusedHeader(name string) bool {
	name = textproto.CanonicalMIMEHeaderKey(strings.ReplaceAll(name, "_", "-"))
	switch name {
	case "Accept-Encoding", "Content-Length", "Cookie", "Expect", "Forwarded", "Host", "If-Range", "Origin", "Range", "Referer", "Via",
		"X-Method-Override", "X-Real-Ip":
		return true
	}
	for _, prefix := range []string{"Sec-", "X-Envoy-", "X-Forwarded-", "X-Http-", "X-Original-", "X-Rewrite-"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return slices.Contains(connectionHeaders(), name)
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

// authenticate puts value wherever the agent's tool put the placeholder, as if
// the tool had known it: in the path, the query, a header or the body. The
// rest stays as it was written. A request without the placeholder and without
// a login of its own gets the usual one. One with its own keeps it: some sites
// hand out short-lived tokens for follow-up requests, and those must arrive
// unchanged.
func (r *UpstreamRequest) authenticate(secret vault.Secret, value string) error {
	fill := substitution{placeholder: secret.Placeholder(), value: value}
	usual := ""
	if !r.hasLogin() {
		usual = r.usualLogin(value)
	}
	inBody, unknown, err := r.fillBody(fill)
	if err != nil {
		return err
	}
	inURL, err := r.fillURL(fill)
	if err != nil {
		return err
	}
	if inHeader := r.fillHeader(fill); !inBody && !unknown && !inURL && !inHeader && usual != "" {
		r.Header.Set("Authorization", usual)
	}
	return nil
}

// fillURL puts the value in the path and the query, and reports whether the
// placeholder was there.
func (r *UpstreamRequest) fillURL(fill substitution) (bool, error) {
	path, inPath := fill.escaped(url.PathEscape).text(r.URL.EscapedPath())
	if inPath {
		// The value must not make a parent folder of what is around it either.
		plain, err := url.PathUnescape(path)
		if err != nil || vault.CheckPath(path) != nil {
			return false, vault.ErrInvalidRequest
		}
		r.URL.Path, r.URL.RawPath = plain, path
	}
	query, inQuery := fill.escaped(url.QueryEscape).text(r.URL.RawQuery)
	r.URL.RawQuery = query
	return inPath || inQuery, nil
}

// fillHeader puts the value in the headers, and reports whether the
// placeholder was there.
func (r *UpstreamRequest) fillHeader(fill substitution) bool {
	inHeader := false
	for _, values := range r.Header {
		for i := range values {
			filled, found := fill.header(values[i])
			values[i], inHeader = filled, inHeader || found
		}
	}
	return inHeader
}

// fillBody puts the value in the body, and reports whether the placeholder was
// there. That is unknown for a body of unknown length: it is sent as it
// arrives, so its end comes after the headers.
//
// The site is told the length before it gets the body, and the value has
// another length than the placeholder. So a short body is read first. A longer
// one with the placeholder near its start is sent without its length. Without
// one there it keeps its length, which some sites insist on for uploads, and a
// placeholder further on ends the request.
func (r *UpstreamRequest) fillBody(fill substitution) (found, unknown bool, err error) {
	// What Git sends has checksums, and never a login.
	if r.ContentLength == 0 || vault.IsGitRequest(r.Method, r.URL.Path, r.URL.RawQuery) {
		return false, false, nil
	}
	contentType := r.Header.Get("Content-Type")
	if r.ContentLength < 0 {
		r.Body = &filledBody{substitution: fill.forBody(contentType, nil), source: r.Body}
		return false, true, nil
	}
	start, err := io.ReadAll(io.LimitReader(r.Body, min(r.ContentLength, vault.BodySearchLimit)))
	if err != nil {
		return false, false, vault.ErrInvalidRequest
	}
	fill = fill.forBody(contentType, start)
	if r.ContentLength <= vault.BodySearchLimit {
		filled, _, found := fill.fill(start, true)
		r.Body, r.ContentLength = wholeBody{bytes.NewReader(filled), r.Body}, int64(len(filled))
		return found, false, nil
	}
	_, _, found = fill.fill(start, false)
	r.Body = &filledBody{substitution: fill, source: r.Body, buffer: start, fixed: !found}
	if found {
		r.ContentLength = -1
	}
	return found, false, nil
}

// hasLogin reports whether the agent's tool gave the request a login.
func (r *UpstreamRequest) hasLogin() bool {
	for name, values := range r.Header {
		if loginHeader(name) && strings.TrimSpace(strings.Join(values, "")) != "" {
			return true
		}
	}
	for _, pair := range strings.FieldsFunc(r.URL.RawQuery, func(c rune) bool { return c == '&' || c == ';' }) {
		if name, value, _ := strings.Cut(pair, "="); value != "" && loginParameter(name) {
			return true
		}
	}
	return false
}

// usualLogin is the login for a request that came without one: what Git hosts
// take for Git, and a bearer token for everything else.
func (r *UpstreamRequest) usualLogin(value string) string {
	largeFiles := strings.Contains(r.URL.Path, "/info/lfs/")
	if largeFiles || vault.IsGitRequest(r.Method, r.URL.Path, r.URL.RawQuery) {
		return basicLogin(vault.GitUsername, value)
	}
	return "Bearer " + value
}

// loginHeader reports whether a header holds a login: Authorization, or a name
// such as X-Api-Key or X-Shopify-Access-Token, with at most one word for the
// company. A name that also has other uses, such as X-Csrf-Token, does not
// count.
func loginHeader(name string) bool {
	name = strings.ToLower(name)
	switch name {
	case "authorization", "accesskey", "dd-application-key", "fastly-key", "ocp-apim-subscription-key", "x-appwrite-key", "x-cg-demo-api-key",
		"x-cg-pro-api-key", "x-cmc_pro_api_key", "x-functions-key", "x-hasura-admin-secret", "x-honeycomb-team",
		"x-postmark-account-token", "x-postmark-server-token", "x-rapidapi-key",
		"x-shopify-storefront-access-token":
		return true
	}
	name = strings.TrimPrefix(name, "x-")
	for _, ending := range []string{"api-key", "apikey", "api-token", "access-token", "auth-token", "auth-key"} {
		company, ok := strings.CutSuffix(name, ending)
		if ok && (company == "" || strings.Index(company, "-") == len(company)-1) {
			return true
		}
	}
	return false
}

// loginParameter reports whether a URL parameter holds a login. The signature
// of a presigned address is one too. A name that also has other uses, such as
// key, does not count, and one that sites may read differently does.
func loginParameter(raw string) bool {
	name, ok := vault.ParameterName(raw)
	if !ok {
		return true
	}
	switch name {
	case "api_key", "apikey", "api_token", "access_key", "access_token", "auth", "auth_token", "token",
		"awsaccesskeyid", "x_amz_credential", "x_amz_signature", "x_goog_credential", "x_goog_signature":
		return true
	}
	return false
}

// basicLogin encodes a username and password as Basic login does.
func basicLogin(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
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
	if location, err := requested.Parse(header.Get("Location")); err == nil && header.Get("Location") != "" {
		header.Set("Location", location.String())
	}
	for _, values := range header {
		for i := range values {
			values[i] = redactor.text(values[i])
		}
	}
	// Only an address that is at the site itself: elsewhere the token in the
	// gateway's address would leave with the next request. The gateway's comes
	// after the search, which would break it if it contained a short value.
	base := redactor.text(secret.BaseURL + "/")
	if rest, ok := strings.CutPrefix(header.Get("Location"), base); ok {
		header.Set("Location", address+"/"+rest)
	}
	for i, link := range header["Link"] {
		header["Link"][i] = strings.ReplaceAll(link, "<"+base, "<"+address+"/")
	}
	return Response{Status: r.Status, Header: header, Body: redactor.reader(r.Body)}, nil
}
