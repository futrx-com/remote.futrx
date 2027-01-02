package applications

import (
	"context"
	"errors"
	"time"
)

// ErrMailUnavailable hides the provider's error, which may contain secrets.
var ErrMailUnavailable = errors.New("mail operation unavailable")

// Mail asks Remote to act on a mailbox for the duration of a backend request.
// The signed-in actor, app, project, endpoints and password remain host-owned.
type Mail interface {
	Do(context.Context, MailRequest) (MailResult, error)
}

// MailFunc adapts an operation handler to Mail.
type MailFunc func(context.Context, MailRequest) (MailResult, error)

// Do calls the supplied handler.
func (f MailFunc) Do(ctx context.Context, in MailRequest) (MailResult, error) {
	return f(ctx, in)
}

// Mail returns the project mailbox capability, or nil on requests without it.
// Concurrent calls are safe. Do not retain it after Handle returns.
func (r Request) Mail() Mail { return r.mail }

// WithMail returns a copy with a request-scoped capability for the host
// transport or a backend test. The capability is never serialized.
func (r Request) WithMail(mail Mail) Request {
	r.secrets, r.mail = nil, mail
	return r
}

// MailAccount identifies a protected mail login in the installation's project.
// Revision changes when the saved login changes. Pin it when reviewing mail.
type MailAccount struct {
	ID       string
	Address  string
	Protocol string
	Revision string
}

// MailRequest describes an accounts, list, message, thread, archive, trash or send operation.
type MailRequest struct {
	Action   string
	Account  string
	Revision string
	// List filters the mailbox by search text or selects the sent folder.
	Query string
	Sent  bool
	// Message, thread, archive and trash identify an exact message using UIDVALIDITY.
	// Moves accept only INBOX and use the provider’s existing destination.
	Folder   string
	UID      uint32
	Validity uint32
	// Section selects one MIME part for message. Leave it empty to read
	// the headers, body text and attachment metadata.
	Section []int
	// Send supplies the SMTP envelope recipients and complete message.
	Recipients []string
	Raw        []byte
}

// MailMessage contains an IMAP message or a bounded prefix for a preview.
// Treat all message bytes as untrusted, including headers.
type MailMessage struct {
	Folder    string
	UID       uint32
	Validity  uint32
	Date      time.Time
	Unread    bool
	Truncated bool
	Raw       []byte
	// For message, Raw contains headers and Parts describes the MIME tree.
	Parts []MailPart
}

// MailPart identifies one MIME leaf. Data retains the transfer encoding.
// Message reads include bounded body text. Request a Section to load a file.
type MailPart struct {
	Section                      []int
	MediaType, Charset, Encoding string
	Filename, ContentID          string
	Size                         uint32
	Attachment, Truncated        bool
	Data                         []byte
}

// MailResult contains the accounts, fetched messages or send outcome.
// On successful send, Saved reports whether an IMAP sent copy was stored.
type MailResult struct {
	Accounts []MailAccount
	Messages []MailMessage
	Saved    bool
}
