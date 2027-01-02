package applications

import (
	"context"
	"errors"
	"net"
)

// ErrSecretUnavailable covers missing, revoked, inaccessible and failed operations.
// Provider errors and credentials never leave the vault.
var ErrSecretUnavailable = errors.New("project secret unavailable")

// Secrets is shared by the host handlers of Remote and packaged FutrX apps.
// Remote binds it to the caller, project and lifetime of one request.
// Only mail operations have an agent interface. Other network calls require
// an interactive POST. Never forward arbitrary browser requests to these methods.
type Secrets interface {
	List(context.Context) ([]SecretInfo, error)
	HTTP(context.Context, SecretHTTPRequest) (SecretHTTPResponse, error)
	Dial(context.Context, string) (net.Conn, error)
	Mail() Mail
}

// SecretInfo describes how to use a login without returning its value.
// HTTP placeholders can be inserted in requests to the saved site.
type SecretInfo struct {
	Key, Protocol, Username, Database, Revision, Placeholder string
}

// SecretHTTPRequest uses the saved site as its base. Path must be relative to
// that site and start with a slash. Remote defaults to bearer authentication.
type SecretHTTPRequest struct {
	Key, Method, Path, RawQuery string
	Header                      map[string][]string
	Body                        []byte
}

// SecretHTTPResponse contains the filtered reply. Redirects are not followed.
type SecretHTTPResponse struct {
	Status int
	Header map[string][]string
	Body   []byte
}

// Secrets returns the installation's project capability, or nil if unavailable.
func (r Request) Secrets() Secrets { return r.secrets }

// WithSecrets attaches a host-provided capability to a request or test fixture.
// Neither the capability nor the credentials are part of the serialized request.
func (r Request) WithSecrets(s Secrets) Request {
	r.secrets, r.mail = s, nil
	if s != nil {
		r.mail = s.Mail()
	}
	return r
}
