package service

import (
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

// placement is one place in a request where the placeholder is replaced: a
// header's value, or a pair in the query when header is empty.
type placement struct {
	header string
	index  int
	filled string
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
	// CoinMarketCap's login header is the exception.
	return strings.Contains(name, "_") && name != "X-Cmc_pro_api_key"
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
func (r *UpstreamRequest) authenticate(secret vault.Secret, value string) error {
	placeholder := secret.Placeholder()
	switch secret.Auth.Type {
	case vault.AuthAuto:
		return r.fillIn(secret, value)
	case vault.AuthBearer:
		r.setHeader("Authorization", placeholder, "Bearer "+value)
	case vault.AuthBasic:
		r.setHeader("Authorization", placeholder, basicLogin(secret.Auth.Name, value))
	case vault.AuthHeader:
		r.setHeader(secret.Auth.Name, placeholder, value)
	case vault.AuthQuery:
		r.setParameter(secret.Auth.Name, placeholder, value)
	}
	return nil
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

// fillIn puts value where the agent's tool put the placeholder, and adds the
// usual login to a request without any. The agent chooses the place, so it
// must be one where logins go: elsewhere a site could store the value and show
// it to others. And it must be the only login, because some sites pass the
// rest of a request on to an address the agent names.
func (r *UpstreamRequest) fillIn(secret vault.Secret, value string) error {
	placeholder := secret.Placeholder()
	if holds(r.URL.Path, placeholder) {
		return vault.ErrPlacement
	}
	// Supabase takes the project's key and a user's login side by side.
	supabase := strings.HasSuffix(r.URL.Hostname(), ".supabase.co")
	var places []placement
	ownLogin := false
	for _, name := range slices.Sorted(maps.Keys(r.Header)) {
		login, certain := loginHeader(name)
		for i, current := range r.Header[name] {
			filled, ok := value, strings.TrimSpace(current) == placeholder
			if name == "Authorization" {
				filled, ok = filledLogin(current, placeholder, value)
			}
			switch {
			case login && ok:
				places = append(places, placement{name, i, filled})
			case holds(current, placeholder):
				return vault.ErrPlacement
			case certain && strings.TrimSpace(current) != "" && (!supabase || name != "Authorization"):
				ownLogin = true
			}
		}
	}
	// A request that writes may store its parameters.
	reads := (r.Method == "GET" || r.Method == "HEAD") && !vault.OverridesRequest(r.URL.RawQuery)
	pairs := strings.Split(r.URL.RawQuery, "&")
	for i, pair := range pairs {
		name, rawValue, _ := strings.Cut(pair, "=")
		current, err := url.QueryUnescape(rawValue)
		login, _ := loginParameter(name)
		switch {
		case login && reads && err == nil && current == placeholder:
			places = append(places, placement{"", i, name + "=" + url.QueryEscape(value)})
			continue
		case holds(pair, placeholder) || holds(current, placeholder):
			return vault.ErrPlacement
		}
		for _, part := range strings.Split(pair, ";") {
			name, rawValue, _ := strings.Cut(part, "=")
			_, certain := loginParameter(name)
			ownLogin = ownLogin || certain && rawValue != ""
		}
	}
	switch {
	case len(places) == 0:
		if !ownLogin && r.Header.Get("Authorization") == "" {
			r.Header.Set("Authorization", r.usualLogin(value))
		}
		return nil
	case ownLogin, len(places) > 2, len(places) == 2 && (!supabase || places[0].header != "Apikey" || places[1].header != "Authorization"):
		return vault.ErrPlacement
	}
	for _, place := range places {
		if place.header != "" {
			r.Header[place.header][place.index] = place.filled
		} else {
			pairs[place.index] = place.filled
			r.URL.RawQuery = strings.Join(pairs, "&")
		}
	}
	return nil
}

// usualLogin is the login for a request that came without one: what Git hosts
// take for Git, and a bearer token for everything else.
func (r *UpstreamRequest) usualLogin(value string) string {
	path, err := vault.ParseRequestPath(r.URL.EscapedPath())
	largeFiles := strings.Contains(r.URL.Path, "/info/lfs/")
	if largeFiles || err == nil && vault.IsGitRequest(r.Method, path, r.URL.RawQuery) {
		return basicLogin(vault.GitUsername, value)
	}
	return "Bearer " + value
}

// loginHeader reports whether sites read a login from this header:
// Authorization, or a name such as X-Api-Key, Private-Token or
// X-Shopify-Access-Token, with at most one word for the company. A name that
// also has other uses, such as X-Csrf-Token, is not certain to hold one.
func loginHeader(name string) (login, certain bool) {
	name = strings.ToLower(name)
	switch name {
	case "authorization", "accesskey", "dd-application-key", "fastly-key", "ocp-apim-subscription-key", "x-appwrite-key", "x-cg-demo-api-key",
		"x-cg-pro-api-key", "x-cmc_pro_api_key", "x-functions-key", "x-hasura-admin-secret", "x-honeycomb-team",
		"x-postmark-account-token", "x-postmark-server-token", "x-rapidapi-key",
		"x-shopify-storefront-access-token":
		return true, true
	}
	name = strings.TrimPrefix(name, "x-")
	for _, ending := range []string{"api-key", "apikey", "api-token", "access-token", "auth-token", "auth-key", "token"} {
		company, ok := strings.CutSuffix(name, ending)
		if ok && (company == "" || strings.Index(company, "-") == len(company)-1 && company != "meta-") {
			return true, ending != "token"
		}
	}
	return false, false
}

// loginParameter reports whether sites read a login from this URL parameter,
// and whether it is certain to hold one when an agent fills it in itself. The
// signature of a presigned address is a login too.
func loginParameter(raw string) (login, certain bool) {
	name, ok := vault.ParameterName(raw)
	if !ok {
		return false, true
	}
	switch name {
	case "api_key", "apikey", "api_token", "access_key", "access_token", "auth", "auth_token", "token":
		return true, true
	case "appid", "key":
		return true, false
	case "awsaccesskeyid", "x_amz_credential", "x_amz_signature", "x_goog_credential", "x_goog_signature":
		return false, true
	}
	return false, false
}

// filledLogin returns an Authorization header with value in place of the
// placeholder, and whether it is a login with nothing else around it. A site
// that repeats a part of the header could otherwise be made to cut the value
// in pieces, which are not recognized in its answer.
func filledLogin(header, placeholder, value string) (string, bool) {
	scheme, login, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found {
		scheme, login = "", scheme
	}
	if len(scheme) > vault.MaxSchemeLength || strings.Trim(strings.ToLower(scheme), "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return "", false
	}
	for _, form := range []string{placeholder, "token=" + placeholder, `token="` + placeholder + `"`} {
		if login == form {
			return strings.TrimSpace(scheme + " " + strings.Replace(form, placeholder, value, 1)), true
		}
	}
	username, password, ok := basicPair(scheme, login)
	switch {
	case ok && password == placeholder && !holds(username, placeholder) && len(username) <= vault.MaxUsernameLength:
		return basicLogin(username, value), true
	// A colon in the value would end the username early.
	case ok && username == placeholder && !holds(password, placeholder) && !strings.Contains(value, ":"):
		return basicLogin(value, password), true
	}
	return "", false
}

// holds reports whether text has the placeholder, also inside a Basic login.
// A longer name after it makes it the placeholder of another secret.
func holds(text, placeholder string) bool {
	scheme, login, _ := strings.Cut(strings.TrimSpace(text), " ")
	if username, password, ok := basicPair(scheme, login); ok {
		text = username + ":" + password
	}
	for {
		_, after, found := strings.Cut(text, placeholder)
		if !found {
			return false
		}
		if after == "" || !vault.ValidVariable("_"+after[:1]) {
			return true
		}
		text = after
	}
}

// basicPair decodes the username and password of a Basic login.
func basicPair(scheme, login string) (username, password string, ok bool) {
	if !strings.EqualFold(scheme, "Basic") {
		return "", "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(login))
	if err != nil {
		return "", "", false
	}
	return strings.Cut(string(decoded), ":")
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
