package network

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// PublicDNS answers the installer's pre-flight question: does the hostname
// point at this server in public DNS?
//
// A records are resolved the way Let's Encrypt will, from public DNS over
// HTTPS. The local resolver is deliberately bypassed because /etc/hosts wins
// there, and Ubuntu maps the machine's own FQDN to 127.0.1.1 — exactly the
// case when the Remote hostname is also the server's hostname.
type PublicDNS struct {
	// Client queries the DNS-over-HTTPS resolvers.
	Client *http.Client
	// IPClient queries the public-IP echo endpoints over IPv4 only.
	IPClient *http.Client
	// Resolvers are DNS-over-HTTPS JSON endpoints, tried in order.
	Resolvers []string
	// IPEndpoints echo the caller's public IPv4 address, tried in order.
	IPEndpoints []string
	// LookupIPv4 resolves through the local stack when no public resolver
	// answers.
	LookupIPv4 func(ctx context.Context, name string) ([]string, error)
}

// errHTTPStatus is an HTTP error status returned by a public endpoint.
type errHTTPStatus struct {
	code int
}

const (
	// dohTimeout bounds one DNS-over-HTTPS query.
	dohTimeout = 8 * time.Second
	// ipEndpointTimeout bounds one public-IP echo request.
	ipEndpointTimeout = 5 * time.Second
	// responseLimit bounds how much of a response body is read.
	responseLimit = 1 << 20
	// ipEndpointUserAgent identifies the public-IP echo requests as curl, as
	// the shell installer's were: ifconfig.me answers other clients, such as
	// browsers, with an HTML page instead of the bare address.
	ipEndpointUserAgent = "curl/8"
)

var (
	// dohAddressPattern finds IPv4 "data" fields in a DNS JSON answer; CNAME
	// targets are not addresses and do not match.
	dohAddressPattern = regexp.MustCompile(`"data"\s*:\s*"((?:[0-9]{1,3}\.){3}[0-9]{1,3})"`)
)

// NewPublicDNS returns a PublicDNS that asks Cloudflare and Google over HTTPS,
// detects the server address through three IPv4 echo services, and falls back
// to the system resolver.
func NewPublicDNS() PublicDNS {
	dialer := &net.Dialer{Timeout: ipEndpointTimeout}
	ipv4Transport := http.DefaultTransport.(*http.Transport).Clone()
	ipv4Transport.DialContext = func(ctx context.Context, _, address string) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp4", address)
	}
	return PublicDNS{
		Client:      &http.Client{},
		IPClient:    &http.Client{Transport: ipv4Transport},
		Resolvers:   []string{"https://cloudflare-dns.com/dns-query", "https://dns.google/resolve"},
		IPEndpoints: []string{"https://api.ipify.org", "https://ifconfig.me", "https://ipv4.icanhazip.com"},
		LookupIPv4: func(ctx context.Context, name string) ([]string, error) {
			addresses, err := net.DefaultResolver.LookupIP(ctx, "ip4", name)
			names := make([]string, 0, len(addresses))
			for _, address := range addresses {
				names = append(names, address.String())
			}
			return names, err
		},
	}
}

// ResolveA returns the public A records of name, sorted and de-duplicated.
// No addresses is a valid answer, not an error. A resolver reply carrying a
// Status is authoritative even when it lists no addresses (NXDOMAIN), so the
// next resolver is not asked. Only when no public resolver is reachable does
// it fall back to the local stack, dropping loopback answers that could only
// have come from /etc/hosts.
func (p PublicDNS) ResolveA(ctx context.Context, name string) ([]string, error) {
	for _, resolver := range p.Resolvers {
		body, err := p.get(ctx, p.Client, resolver+"?name="+url.QueryEscape(name)+"&type=A", dohTimeout, http.Header{"Accept": {"application/dns-json"}})
		if err != nil || !strings.Contains(body, `"Status"`) {
			continue
		}
		var addresses []string
		for _, match := range dohAddressPattern.FindAllStringSubmatch(body, -1) {
			addresses = append(addresses, match[1])
		}
		return sortedUnique(addresses), nil
	}
	if p.LookupIPv4 == nil {
		return nil, ctx.Err()
	}
	local, _ := p.LookupIPv4(ctx, name)
	var addresses []string
	for _, address := range local {
		if !strings.HasPrefix(address, "127.") {
			addresses = append(addresses, address)
		}
	}
	return sortedUnique(addresses), nil
}

// ServerIPv4 returns this server's public IPv4 address from the first echo
// endpoint that answers with one, or "" when none does. An answer that is not
// an IPv4 address, such as an HTML error or captive-portal page, counts as no
// answer.
func (p PublicDNS) ServerIPv4(ctx context.Context) string {
	client := p.IPClient
	if client == nil {
		client = p.Client
	}
	for _, endpoint := range p.IPEndpoints {
		body, err := p.get(ctx, client, endpoint, ipEndpointTimeout, http.Header{"User-Agent": {ipEndpointUserAgent}})
		if err != nil {
			continue
		}
		address := strings.Join(strings.Fields(body), "")
		if ip := net.ParseIP(address); ip != nil && ip.To4() != nil {
			return ip.String()
		}
	}
	return ""
}

// get fetches target with header within timeout and fails on HTTP error
// statuses, as `curl -f` does.
func (PublicDNS) get(ctx context.Context, client *http.Client, target string, timeout time.Duration, header http.Header) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	for name, values := range header {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		return "", &url.Error{Op: "GET", URL: target, Err: errHTTPStatus{response.StatusCode}}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, responseLimit))
	return string(body), err
}

// Error names the status code.
func (e errHTTPStatus) Error() string {
	return http.StatusText(e.code)
}

// sortedUnique returns values sorted with duplicates removed.
func sortedUnique(values []string) []string {
	sort.Strings(values)
	unique := values[:0]
	for i, value := range values {
		if i == 0 || value != values[i-1] {
			unique = append(unique, value)
		}
	}
	if len(unique) == 0 {
		return nil
	}
	return unique
}
