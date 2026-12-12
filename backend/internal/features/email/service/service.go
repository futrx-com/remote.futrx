// Package service is the email feature's business logic: the server's single
// SMTP configuration, the branded messages other features compose through the
// Mailer, and who may change or test the configuration.
//
// The feature's constants and errors are in the email package one folder up.
// Code outside the feature imports this package as emailservice.
package service

import (
	"context"
	"fmt"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/storage"
)

// Service owns the policy for the server's single SMTP configuration:
// validate, verify, persist, send. The protocol itself is delegated to a
// Sender.
type Service struct {
	store  ConfigurationStore
	sender Sender
}

// ConfigurationStore persists the single server-wide SMTP configuration.
// Configuration returns (nil, nil) when nothing has ever been saved - that
// absence is the correct "not configured" state, not an error. storage.Store
// implements it.
type ConfigurationStore interface {
	Configuration(ctx context.Context) (*email.SMTPConfiguration, error)
	Save(ctx context.Context, cfg email.SMTPConfiguration) error
	Delete(ctx context.Context) error
}

// Sender speaks the outbound SMTP protocol against a validated configuration.
// The composition layer supplies the real SMTP client from integration/smtp;
// tests supply a recorder.
type Sender interface {
	Verify(ctx context.Context, cfg email.SMTPConfiguration) error
	Send(ctx context.Context, cfg email.SMTPConfiguration, msg Message) error
}

var _ ConfigurationStore = (*storage.Store)(nil)

// Open returns a Service over the SMTP configuration in dataDir that sends
// through sender. The wiring calls it; tests use New.
func Open(dataDir string, sender Sender) *Service {
	return New(storage.New(dataDir), sender)
}

// New builds a Service. It is total: a nil store or sender simply makes the
// feature report ErrNotConfigured everywhere instead of panicking, matching
// how the rest of this repository degrades an unavailable dependency instead
// of refusing to boot.
func New(store ConfigurationStore, sender Sender) *Service {
	return &Service{store: store, sender: sender}
}

// Settings reports the stored configuration's secret-free projection to an
// administrator. A store holding nothing is reported as a nil Configuration
// with a nil error; only a real I/O failure is an error.
func (s *Service) Settings(ctx context.Context, caller coreaccess.Caller) (SMTPSettings, error) {
	if err := requireAdmin(caller); err != nil {
		return SMTPSettings{}, err
	}
	return s.settings(ctx)
}

// Configure validates req against the stored configuration, verifies the
// resulting candidate against the live server, and only on success persists
// it. A failed validation or verification leaves any previously stored
// configuration untouched, so a bad edit cannot break a working setup. Only
// an administrator may configure, and an unrecognized TLS or authentication
// mode is rejected before anything else is checked.
func (s *Service) Configure(ctx context.Context, caller coreaccess.Caller, req ConfigureRequest) (SMTPSettings, error) {
	if err := requireAdmin(caller); err != nil {
		return SMTPSettings{}, err
	}
	if !req.TLSMode.Valid() {
		return SMTPSettings{}, email.ErrUnrecognizedTLSMode
	}
	if !req.Authentication.Valid() {
		return SMTPSettings{}, email.ErrUnrecognizedAuthentication
	}
	if !s.configured() {
		return SMTPSettings{}, email.ErrNotConfigured
	}
	current, err := s.store.Configuration(ctx)
	if err != nil {
		return SMTPSettings{}, err
	}
	candidate, err := buildCandidate(current, req)
	if err != nil {
		return SMTPSettings{}, err
	}
	if err := s.sender.Verify(ctx, candidate); err != nil {
		return SMTPSettings{}, fmt.Errorf("%w: %v", email.ErrVerificationFailed, err)
	}
	if err := s.store.Save(ctx, candidate); err != nil {
		return SMTPSettings{}, err
	}
	return SMTPSettings{Configuration: Public(&candidate)}, nil
}

// SendTest sends a fixed test message to recipient using the stored
// configuration. Only an administrator may send one. It is marked Required:
// unlike mail a feature raises for a user, an unconfigured server here is an
// error, not a silent no-op, because an administrator asked directly and must
// be told.
func (s *Service) SendTest(ctx context.Context, caller coreaccess.Caller, recipient string) error {
	if err := requireAdmin(caller); err != nil {
		return err
	}
	if !s.configured() {
		return email.ErrNotConfigured
	}
	return s.mail().
		To(recipient).
		Subject("Remote test email").
		Heading("Your test email worked!").
		Text("This confirms that your Remote server’s email settings are configured correctly.").
		Required().
		Send(ctx)
}

// Disable removes any stored configuration. Only an administrator may
// disable email. It is idempotent: with no store wired there is nothing to
// remove, so that is not an error either.
func (s *Service) Disable(ctx context.Context, caller coreaccess.Caller) error {
	if err := requireAdmin(caller); err != nil {
		return err
	}
	if !s.configured() {
		return nil
	}
	return s.store.Delete(ctx)
}

// configured reports whether the service has both a store and a sender.
func (s *Service) configured() bool {
	return s != nil && s.store != nil && s.sender != nil
}

// settings reads the stored configuration's secret-free projection without
// checking who is asking. The Mailer uses it to decide whether mail can be
// sent at all.
func (s *Service) settings(ctx context.Context) (SMTPSettings, error) {
	if !s.configured() {
		return SMTPSettings{}, email.ErrNotConfigured
	}
	cfg, err := s.store.Configuration(ctx)
	if err != nil {
		return SMTPSettings{}, err
	}
	return SMTPSettings{Configuration: Public(cfg)}, nil
}

// send delivers one already-composed message with the stored configuration.
// It is the single point where a Message meets the sender, used by SendTest
// and by Mailer; composition and recipient policy belong to the caller.
func (s *Service) send(ctx context.Context, msg Message) error {
	if !s.configured() {
		return email.ErrNotConfigured
	}
	cfg, err := s.store.Configuration(ctx)
	if err != nil {
		return err
	}
	if cfg == nil {
		return email.ErrNotConfigured
	}
	if err := s.sender.Send(ctx, *cfg, msg); err != nil {
		return fmt.Errorf("%w: %v", email.ErrSendFailed, err)
	}
	return nil
}

// mail starts composing a message this package sends itself (SendTest), bound
// to this Service alone. It has no Directory - ToUser is not used here - and
// no concurrency limit of its own, since it never overlaps with Mailer's
// bounded background sends.
func (s *Service) mail() *Mail {
	return &Mail{mailer: &Mailer{svc: s}}
}
