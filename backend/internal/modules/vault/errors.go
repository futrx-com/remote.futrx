package vault

import "errors"

var (
	ErrUnavailable    = errors.New("protected secrets are not configured on this server")
	ErrNotFound       = errors.New("protected secret not found")
	ErrInvalidKey     = errors.New("invalid name (must match [A-Za-z_][A-Za-z0-9_]* and have at most 124 characters)")
	ErrReservedKey    = errors.New("this name is reserved by the system; choose another one")
	ErrVariableTaken  = errors.New("another secret in this project already uses this name, or this name with _URL at the end; choose another one")
	ErrInvalidSite    = errors.New("the site must be an https:// address without a username, query or fragment")
	ErrTooManySecrets = errors.New("this project already has the maximum number of protected secrets")
	ErrInvalidValue   = errors.New("the value must have 16 to 8192 characters: plain letters, digits and symbols, without line breaks or spaces around it")
	ErrValueRequired  = errors.New("enter the value again: it is required for a new secret and whenever the site changes")
	ErrPlainSecret    = errors.New("a secret with this name already exists and agents can read it. Delete it first, then protect a newly created value here")
	// ErrUnreadable means the stored value cannot be decrypted: the key file
	// is gone or replaced, or the record was changed outside Remote.
	ErrUnreadable = errors.New("the stored value cannot be read on this server; enter it again")

	// ErrOtherKey means that values were encrypted with a key that is no
	// longer in the key file.
	ErrOtherKey = errors.New("the vault key was replaced; put the right one back, or enter the values stored under it again")

	ErrInvalidGrant = errors.New("this address is not valid. It works only while the agent run it was given to is active, from the project's container on this server")
	ErrOnlyInRuns   = errors.New("this secret works only during an agent run. Someone who manages the project's secrets can allow use outside agent runs under Protected secrets")
	ErrAccess       = errors.New("the user this agent works for no longer has access to the project")
	// ErrUnreachable means the project's container could not reach the
	// gateway, so nothing there may depend on it yet.
	ErrUnreachable    = errors.New("the project's container does not reach this server's gateway")
	ErrInvalidRequest = errors.New("invalid request: check the path and query, and send no body with GET")
	// ErrPlacement means the placeholder is in a header that stays behind.
	ErrPlacement = errors.New("the placeholder is in a header that is not passed on to the site, such as Referer or Proxy-Authorization; " +
		"put it in another header, the address or the body")
	// ErrLatePlaceholder means the site was already told the length of the
	// body when the placeholder came. It got only the part before it.
	ErrLatePlaceholder = errors.New("the placeholder comes too late in this large body; put it in the first 256 KB, such as before a file, or send the body in chunks without its length")
	ErrMethod          = errors.New("this method cannot be used with a protected secret")
	ErrTooManyChanges  = errors.New("this agent run has made too many requests that change something; start a new run")
	// ErrBlockedAddress means the site resolves to this server or a private
	// network, which the gateway must not open to agents.
	ErrBlockedAddress = errors.New("the site is on this server or a private network, which protected secrets cannot reach")
	// ErrUpstream means the site could not be reached or broke off.
	ErrUpstream = errors.New("the site could not be reached")
	// ErrUncheckable means a response could not be searched for the value.
	ErrUncheckable = errors.New("the site sent a compressed or partial answer, which cannot be checked for the secret")
)
