package network

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

// dohServer answers every query with body and counts requests.
func dohServer(t *testing.T, status int, body string, calls *int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(calls, 1)
		if r.Header.Get("Accept") != "application/dns-json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if r.URL.Query().Get("type") != "A" || r.URL.Query().Get("name") == "" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

// publicDNS returns a PublicDNS on test resolvers and a scripted local
// lookup.
func publicDNS(resolvers []string, local []string) PublicDNS {
	return PublicDNS{
		Client:    &http.Client{},
		Resolvers: resolvers,
		LookupIPv4: func(context.Context, string) ([]string, error) {
			return local, nil
		},
	}
}

func TestResolveAParsesAnswers(t *testing.T) {
	cases := map[string]struct {
		body string
		want []string
	}{
		"cname data ignored": {
			body: `{"Status":0,"Answer":[{"name":"a.example","type":5,"data":"target.example."},{"name":"target.example","type":1,"TTL":300,"data":"203.0.113.7"}]}`,
			want: []string{"203.0.113.7"},
		},
		"spaced json": {
			body: `{"Status": 0, "Answer": [{"data" : "198.51.100.9"}]}`,
			want: []string{"198.51.100.9"},
		},
		"sorted unique": {
			body: `{"Status":0,"Answer":[{"data":"203.0.113.9"},{"data":"203.0.113.7"},{"data":"203.0.113.9"}]}`,
			want: []string{"203.0.113.7", "203.0.113.9"},
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			var calls int32
			server := dohServer(t, http.StatusOK, test.body, &calls)
			got, err := publicDNS([]string{server.URL}, nil).ResolveA(context.Background(), "a.example")
			if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Fatalf("ResolveA = %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestResolveANXDomainIsAuthoritative(t *testing.T) {
	var first, second int32
	nx := dohServer(t, http.StatusOK, `{"Status":3,"Question":[{"name":"nope.example","type":1}]}`, &first)
	other := dohServer(t, http.StatusOK, `{"Status":0,"Answer":[{"data":"203.0.113.7"}]}`, &second)
	got, err := publicDNS([]string{nx.URL, other.URL}, []string{"203.0.113.8"}).ResolveA(context.Background(), "nope.example")
	if err != nil || len(got) != 0 {
		t.Fatalf("ResolveA = %q, %v; want no addresses", got, err)
	}
	if second != 0 {
		t.Fatal("NXDOMAIN fell through to a second resolver")
	}
}

func TestResolveASkipsFailedResolver(t *testing.T) {
	var broken, healthy int32
	failing := dohServer(t, http.StatusBadGateway, `{"Status":0,"Answer":[{"data":"192.0.2.1"}]}`, &broken)
	noStatus := dohServer(t, http.StatusOK, `<html>captive portal</html>`, &broken)
	good := dohServer(t, http.StatusOK, `{"Status":0,"Answer":[{"data":"203.0.113.7"}]}`, &healthy)
	got, _ := publicDNS([]string{failing.URL, noStatus.URL, good.URL}, nil).ResolveA(context.Background(), "a.example")
	if !reflect.DeepEqual(got, []string{"203.0.113.7"}) {
		t.Fatalf("ResolveA = %q", got)
	}
}

func TestResolveALocalFallbackDropsLoopback(t *testing.T) {
	unreachable := []string{"http://127.0.0.1:1/dns-query"}
	// The regression this guards: with public resolvers unreachable, the
	// local stack's /etc/hosts entry for the machine's own FQDN must not be
	// mistaken for a public A record.
	got, err := publicDNS(unreachable, []string{"127.0.1.1"}).ResolveA(context.Background(), "srv.example")
	if err != nil || len(got) != 0 {
		t.Fatalf("loopback leaked into the result: %q, %v", got, err)
	}
	got, _ = publicDNS(unreachable, []string{"127.0.1.1", "203.0.113.7"}).ResolveA(context.Background(), "box.example")
	if !reflect.DeepEqual(got, []string{"203.0.113.7"}) {
		t.Fatalf("expected fallback to keep 203.0.113.7, got %q", got)
	}
	failing := publicDNS(unreachable, nil)
	failing.LookupIPv4 = func(context.Context, string) ([]string, error) { return nil, errors.New("no such host") }
	if got, err := failing.ResolveA(context.Background(), "missing.example"); err != nil || len(got) != 0 {
		t.Fatalf("a missing name must be a valid empty answer: %q, %v", got, err)
	}
}

func TestServerIPv4UsesFirstAnsweringEndpoint(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(down.Close)
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("  \n"))
	}))
	t.Cleanup(empty.Close)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(" 203.0.113.7\n"))
	}))
	t.Cleanup(up.Close)
	dns := PublicDNS{IPClient: &http.Client{}, IPEndpoints: []string{down.URL, empty.URL, up.URL}}
	if got := dns.ServerIPv4(context.Background()); got != "203.0.113.7" {
		t.Fatalf("ServerIPv4 = %q", got)
	}
	dns.IPEndpoints = []string{down.URL}
	if got := dns.ServerIPv4(context.Background()); got != "" {
		t.Fatalf("ServerIPv4 with no answer = %q", got)
	}
}

func TestServerIPv4SkipsAnswersThatAreNotIPv4(t *testing.T) {
	var agents []string
	answer := func(body string) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			agents = append(agents, r.Header.Get("User-Agent"))
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	dns := PublicDNS{IPClient: &http.Client{}, IPEndpoints: []string{
		answer("<!DOCTYPE html>\n<html><body>203.0.113.9</body></html>\n"),
		answer("2001:db8::1\n"),
		answer("999.1.1.1\n"),
		answer("203.0.113.7\n"),
	}}
	if got := dns.ServerIPv4(context.Background()); got != "203.0.113.7" {
		t.Fatalf("ServerIPv4 = %q, want the first IPv4 answer", got)
	}
	for _, agent := range agents {
		if !strings.HasPrefix(agent, "curl/") {
			t.Fatalf("User-Agent = %q; the echo services answer curl with the bare address", agent)
		}
	}
	dns.IPEndpoints = dns.IPEndpoints[:3]
	if got := dns.ServerIPv4(context.Background()); got != "" {
		t.Fatalf("ServerIPv4 with no IPv4 answer = %q", got)
	}
}
