package vault

import "time"

const (
	// GatewayRoute is where agents send the requests that use a protected
	// secret: GatewayRoute + grant + "/" + key + the path at the site.
	GatewayRoute = "/vault-gateway/"
	// NoticeRoute serves the signed-in user's one-time notice about the
	// secrets that were moved here.
	NoticeRoute = "/api/vault/notice"
	// MoveDelay is how long the server runs before it moves the secrets agents
	// can read here. A failed update has restored the previous version by then,
	// which could not read them. RetryInterval is the time between later
	// attempts, and between those to bring containers up to date.
	MoveDelay     = 3 * time.Minute
	RetryInterval = 15 * time.Minute
	// RequestBodyLimit bounds the body that saves a protected secret.
	RequestBodyLimit = 256 << 10

	// GrantTTL ends a run's access even when the run itself never does.
	GrantTTL = 4 * time.Hour
	// SetupTTL does the same for the setup script, which may take 15 minutes.
	SetupTTL = 20 * time.Minute
	// GrantBytes is a grant's entropy before encoding.
	GrantBytes = 32
	// ProjectTokenKind starts the token in a project's lasting address, which
	// works outside agent runs, and SetupTokenKind one for a setup script. The
	// project's ID follows, and a signature ends both.
	ProjectTokenKind = "project"
	SetupTokenKind   = "setup"
	// ProjectWindow is how long the counters of a lasting address run before
	// they start over.
	ProjectWindow = 24 * time.Hour
	// ContainerAddressTTL is how long a container's network addresses are
	// trusted, and ContainerAddressRetry how soon they may be asked for again
	// for a request from another address.
	ContainerAddressTTL   = 30 * time.Second
	ContainerAddressRetry = 2 * time.Second

	// MinValueLength keeps out short passwords. An answer shows whether it
	// contained the value, so an agent can test guesses, and a short or
	// human-chosen value could be found that way.
	MinValueLength = 16
	// MaxValueLength bounds one value.
	MaxValueLength = 8 << 10
	// MaxEscapeLength is the longest way to write one character that is still
	// recognized in an answer: an HTML reference such as &#x00002F;.
	MaxEscapeLength = 12
	// MaxSchemeLength is the longest name of a login scheme before a value an
	// agent placed, such as Bearer, and MaxUsernameLength the longest username.
	MaxSchemeLength   = 24
	MaxUsernameLength = 128
	// IgnoredPrefix is how many characters at the start of a value may be
	// misread when an answer is searched for it.
	IgnoredPrefix = 4
	// MaxKeyLength is the longest key a project secret may have too.
	MaxKeyLength = 128
	// MaxRules bounds the rules of one secret.
	MaxRules = 100
	// MaxRefusalsRecorded bounds the audit entries for one run's refused
	// requests, so an agent that keeps asking cannot fill the disk. A refused
	// request changed nothing.
	MaxRefusalsRecorded = 1000
	// MaxChangesPerRun bounds the requests other than GET and HEAD in one run.
	// Every one of them is recorded.
	MaxChangesPerRun = 10_000
	// MaxChangesPerDay is the same bound for a project's lasting address.
	MaxChangesPerDay = 100_000
	// MaxPerProject bounds the protected secrets of one project.
	MaxPerProject = 100

	// AddressSuffix follows the key in the default name of the variable that
	// holds a secret's gateway address.
	AddressSuffix = "_URL"
	// PlaceholderPrefix starts what an agent sees instead of a value. The
	// name of the address variable follows it, so the placeholder explains
	// itself to whoever prints it.
	PlaceholderPrefix = "protected-by-remote-send-requests-to-"
)

// How a site expects the secret, as stored and as sent by the page.
const (
	// AuthAuto replaces the placeholder where the agent's own tool put it.
	AuthAuto   = "auto"
	AuthBearer = "bearer"
	AuthBasic  = "basic"
	AuthHeader = "header"
	AuthQuery  = "query"
)

// Rule methods that are not HTTP methods.
const (
	// MethodAny allows every method.
	MethodAny = "*"
	// MethodFetch allows cloning and pulling one Git repository.
	MethodFetch = "FETCH"
	// MethodPush allows pushing to one Git repository, and fetching from it.
	MethodPush = "PUSH"
)

// Services and endpoints of Git's smart HTTP protocol.
const (
	GitUploadPack  = "git-upload-pack"
	GitReceivePack = "git-receive-pack"
	// GitUsername is the username Git hosts take beside an access token.
	GitUsername = "x-access-token"
)
