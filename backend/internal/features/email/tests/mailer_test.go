package tests

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

type fakeDirectory struct {
	addresses map[string]string
	failWith  error // returned for any key not in addresses, instead of email.ErrUnknownRecipient
	lookups   []string
}

func (f *fakeDirectory) Address(_ context.Context, userKey string) (string, error) {
	f.lookups = append(f.lookups, userKey)
	addr, ok := f.addresses[userKey]
	if !ok {
		if f.failWith != nil {
			return "", f.failWith
		}
		return "", email.ErrUnknownRecipient
	}
	return addr, nil
}

// TestMailerToUserSurfacesDirectoryInfrastructureErrors covers the
// distinction UserDirectory (service/user_directory.go) draws between "this
// user does not exist" (ErrUnknownRecipient) and "the directory could not be
// consulted" - a Directory implementation that returns some other error must
// have that error reach the caller unchanged, not be reported as an unknown
// recipient.
func TestMailerToUserSurfacesDirectoryInfrastructureErrors(t *testing.T) {
	infraErr := errors.New("user store unavailable")
	dir := &fakeDirectory{failWith: infraErr}
	mailer, _ := configuredMailer(dir)

	err := mailer.Mail().
		ToUser("someone@example.com").
		Subject("Hello").
		Heading("Hello").
		Send(context.Background())
	if !errors.Is(err, infraErr) {
		t.Fatalf("err = %v, want the underlying infrastructure error, not email.ErrUnknownRecipient", err)
	}
	if errors.Is(err, email.ErrUnknownRecipient) {
		t.Error("an infrastructure failure must not be reported as email.ErrUnknownRecipient")
	}
}

func TestMailerSendUsesStoredCredentials(t *testing.T) {
	mailer, sender := configuredMailer(nil)

	err := mailer.Mail().
		To("someone@example.com").
		Subject("Hello").
		Heading("Hello").
		Text("Body copy.").
		Send(context.Background())
	if err != nil {
		t.Fatalf("Send returned %v", err)
	}
	if len(sender.sentMessages) != 1 {
		t.Fatalf("sent %d messages, want 1", len(sender.sentMessages))
	}
	if got := sender.sentTo[0].FromAddress; got != "server@example.com" {
		t.Errorf("sent as %q, want the stored sender identity", got)
	}
	if got := sender.sentMessages[0].To; got != "someone@example.com" {
		t.Errorf("To = %q", got)
	}
}

func TestMailerUnconfiguredIsASilentNoop(t *testing.T) {
	// A store holding nothing: an administrator has never set up email.
	sender := &fakeSender{}
	mailer := service.NewMailer(service.New(&fakeStore{}, sender), nil)

	if mailer.Enabled(context.Background()) {
		t.Error("Enabled = true with no stored credential")
	}
	err := mailer.Mail().
		To("someone@example.com").
		Subject("Hello").
		Heading("Hello").
		Send(context.Background())
	if err != nil {
		t.Fatalf("Send returned %v, want nil - a feature must not fail because email is unconfigured", err)
	}
	if len(sender.sentMessages) != 0 {
		t.Errorf("sent %d messages, want 0", len(sender.sentMessages))
	}
}

func TestMailerReportsSendFailures(t *testing.T) {
	store := &fakeStore{cfg: &service.SMTPConfiguration{
		Host: "smtp.example.com", Port: 587, TLSMode: email.TLSModeSTARTTLS,
		Authentication: email.AuthenticationPlain, Username: "server@example.com",
		Password: "abcdefghijklmnop", FromAddress: "server@example.com",
	}}
	sender := &fakeSender{sendErr: errors.New("mailbox full")}
	mailer := service.NewMailer(service.New(store, sender), nil)

	err := mailer.Mail().
		To("a@example.com", "b@example.com").
		Subject("Hello").
		Heading("Hello").
		Send(context.Background())
	if !errors.Is(err, email.ErrSendFailed) {
		t.Fatalf("err = %v, want email.ErrSendFailed", err)
	}
	if len(sender.sentMessages) != 2 {
		t.Errorf("attempted %d recipients, want 2 - one failure must not cancel the rest", len(sender.sentMessages))
	}
	if got := strings.Count(err.Error(), "mailbox full"); got != 2 {
		t.Errorf("joined error mentions the cause %d times, want 2", got)
	}
}

func TestMailerSendAsync(t *testing.T) {
	mailer, sender := configuredMailer(nil)

	err := mailer.Mail().
		To("someone@example.com").
		Subject("Hello").
		Heading("Hello").
		SendAsync(context.Background())
	if err != nil {
		t.Fatalf("SendAsync returned %v", err)
	}
	mailer.Wait()

	if len(sender.sentMessages) != 1 {
		t.Fatalf("sent %d messages after Wait, want 1", len(sender.sentMessages))
	}
}

func TestMailerSendAsyncReturnsCompositionErrorsSynchronously(t *testing.T) {
	mailer, sender := configuredMailer(nil)

	err := mailer.Mail().
		To("not an address").
		Subject("Hello").
		Heading("Hello").
		SendAsync(context.Background())
	if !errors.Is(err, email.ErrInvalidRecipient) {
		t.Fatalf("err = %v, want email.ErrInvalidRecipient returned immediately, not just logged", err)
	}
	mailer.Wait()
	if len(sender.sentMessages) != 0 {
		t.Errorf("a mail that failed to compose was still sent")
	}
}

func TestMailRequiredFailsInsteadOfSkippingWhenUnconfigured(t *testing.T) {
	sender := &fakeSender{}
	mailer := service.NewMailer(service.New(&fakeStore{}, sender), nil)

	err := mailer.Mail().
		To("someone@example.com").
		Subject("Your verification code").
		Code("482913").
		Required().
		Send(context.Background())
	if !errors.Is(err, email.ErrNotConfigured) {
		t.Fatalf("err = %v, want email.ErrNotConfigured - a Required mail must not silently vanish", err)
	}
	if len(sender.sentMessages) != 0 {
		t.Error("sent a message despite reporting email.ErrNotConfigured")
	}
}

func TestMailNotRequiredStillSkipsSilentlyWhenUnconfigured(t *testing.T) {
	sender := &fakeSender{}
	mailer := service.NewMailer(service.New(&fakeStore{}, sender), nil)

	err := mailer.Mail().
		To("someone@example.com").
		Subject("A notice").
		Heading("A notice").
		Send(context.Background())
	if err != nil {
		t.Fatalf("Send returned %v, want nil for a non-Required mail", err)
	}
}

// Mail that is not sent is logged with the recipient masked, so the log shows
// a send was attempted without recording the full address. Addresses are
// validated before anything is logged, so only valid ones can reach the log.
func TestSkippedMailLogsAMaskedAddress(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	unconfigured := service.NewMailer(service.New(&fakeStore{}, &fakeSender{}), nil)
	cases := map[string]string{
		"jane.doe@example.com": "j***@example.com",
		"a@example.com":        "a***@example.com",
	}
	for in, want := range cases {
		logged.Reset()
		if err := unconfigured.Mail().To(in).Subject("A notice").Heading("A notice").Send(context.Background()); err != nil {
			t.Fatalf("Send to %q = %v, want a logged no-op", in, err)
		}
		if !strings.Contains(logged.String(), "to "+want+":") || strings.Contains(logged.String(), in) {
			t.Errorf("log for %q = %q, want the address masked as %q", in, logged.String(), want)
		}
	}
}

func TestMailerSendAsyncSurvivesACancelledCallerContext(t *testing.T) {
	mailer, sender := configuredMailer(nil)
	ctx, cancel := context.WithCancel(context.Background())

	mailer.Mail().
		To("someone@example.com").
		Subject("Hello").
		Heading("Hello").
		SendAsync(ctx)
	cancel() // the HTTP request that raised this email is answered and gone
	mailer.Wait()

	if len(sender.sentMessages) != 1 {
		t.Fatalf("sent %d messages, want 1 - the request context must not abort a background send", len(sender.sentMessages))
	}
}

func TestMailerToUser(t *testing.T) {
	dir := &fakeDirectory{addresses: map[string]string{"owner@example.com": "owner@example.com"}}
	mailer, sender := configuredMailer(dir)

	t.Run("resolves a known user", func(t *testing.T) {
		err := mailer.Mail().
			ToUser("owner@example.com").
			Subject("Hello").
			Heading("Hello").
			Send(context.Background())
		if err != nil {
			t.Fatalf("Send returned %v", err)
		}
		if len(dir.lookups) != 1 {
			t.Errorf("directory lookups = %d, want 1", len(dir.lookups))
		}
		if len(sender.sentMessages) != 1 {
			t.Fatalf("sent %d messages, want 1", len(sender.sentMessages))
		}
	})

	t.Run("rejects an unknown user", func(t *testing.T) {
		err := mailer.Mail().
			ToUser("stranger@example.com").
			Subject("Hello").
			Heading("Hello").
			Send(context.Background())
		if !errors.Is(err, email.ErrUnknownRecipient) {
			t.Fatalf("err = %v, want email.ErrUnknownRecipient", err)
		}
	})
}

func TestNilMailerDoesNotPanic(t *testing.T) {
	var mailer *service.Mailer

	if mailer.Enabled(context.Background()) {
		t.Error("nil service.Mailer reports Enabled")
	}
	err := mailer.Mail().
		To("someone@example.com").
		Subject("Hello").
		Heading("Hello").
		Send(context.Background())
	if err != nil {
		t.Errorf("Send on a nil service.Mailer returned %v, want nil", err)
	}
	mailer.Mail().To("someone@example.com").Subject("Hello").Heading("Hello").SendAsync(context.Background())
	mailer.Wait()
}
