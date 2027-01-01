package vault

import "time"

const (
	// GatewayRoute is where agents send the requests that use a protected
	// secret: GatewayRoute + token + "/" + key + the path at the site.
	GatewayRoute = "/vault-gateway/"
	// NoticeRoute serves the signed-in user's one-time variable review notice.
	NoticeRoute = "/api/vault/variable-review"
	// RetryInterval is the time between container refresh attempts.
	RetryInterval = 15 * time.Minute
	// RequestBodyLimit bounds the body that saves a protected secret.
	RequestBodyLimit = 256 << 10

	// RequestTTL ends a request that never ends by itself.
	RequestTTL = 4 * time.Hour
	// CounterWindow is how long a project's change limit applies.
	CounterWindow = 24 * time.Hour
	// ContainerAddressTTL is how long a container's network addresses are
	// trusted, and ContainerAddressRetry how soon they may be asked for again
	// for a request from another address.
	ContainerAddressTTL   = 30 * time.Second
	ContainerAddressRetry = 2 * time.Second

	// MaxEscapeLength is the longest way to write one character that is still
	// recognized in an answer: an HTML reference such as &#x00002F;.
	MaxEscapeLength = 12
	// BodySearchLimit is how much of a request's body is searched for the
	// placeholder before the site is told how long the body is.
	BodySearchLimit = 256 << 10
	// IgnoredPrefix is how many characters at the start of a value may be
	// misread when an answer is searched for it.
	IgnoredPrefix = 4
	// MinSearched is how many characters of a value must match at least, or all
	// of a shorter one. Otherwise any word that ends in "word" would count as
	// the value "password".
	MinSearched = 8
	// MinBase64Searched is how many characters a value must have in Base64 to
	// be searched for there. Fewer, from a value of one or two characters,
	// would match any text.
	MinBase64Searched = 3
	// MaxKeyLength is the longest key a project secret may have too.
	MaxKeyLength = 128
	// MaxChangesPerDay bounds a project's requests that may change something.
	MaxChangesPerDay = 100_000
	// MaxPerProject bounds the protected secrets of one project.
	MaxPerProject = 100

	// AddressSuffix follows the key in the usual name of the variable that
	// holds a secret's gateway address.
	AddressSuffix = "_URL"
	// PlaceholderPrefix starts what an agent sees instead of a value. The
	// name of the address variable follows it, so the placeholder explains
	// itself to whoever prints it.
	PlaceholderPrefix = "protected-by-remote-send-requests-to-"

	// HostCookie starts the name of a cookie that clients only accept for a
	// whole host, which a gateway address is not. So agents get it with
	// RenamedHostCookie instead, and the site gets its own name back.
	HostCookie        = "__Host-"
	RenamedHostCookie = "Gateway-Host-"
)
