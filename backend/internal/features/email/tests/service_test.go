package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

type fakeStore struct {
	cfg       *service.SMTPConfiguration
	saveCalls int
}

func (f *fakeStore) Configuration(context.Context) (*service.SMTPConfiguration, error) {
	return f.cfg, nil
}
func (f *fakeStore) Save(_ context.Context, cfg service.SMTPConfiguration) error {
	f.saveCalls++
	f.cfg = &cfg
	return nil
}
func (f *fakeStore) Delete(context.Context) error {
	f.cfg = nil
	return nil
}

type fakeSender struct {
	verifyErr    error
	sendErr      error
	verifiedWith []service.SMTPConfiguration
	sentTo       []service.SMTPConfiguration
	sentMessages []service.Message
}

func (f *fakeSender) Verify(_ context.Context, cfg service.SMTPConfiguration) error {
	f.verifiedWith = append(f.verifiedWith, cfg)
	return f.verifyErr
}
func (f *fakeSender) Send(_ context.Context, cfg service.SMTPConfiguration, msg service.Message) error {
	f.sentTo = append(f.sentTo, cfg)
	f.sentMessages = append(f.sentMessages, msg)
	return f.sendErr
}

func authenticatedRequest(overrides func(*service.ConfigureRequest)) service.ConfigureRequest {
	password := "s3cret-value"
	req := service.ConfigureRequest{
		Host:           "smtp.example.com",
		Port:           587,
		TLSMode:        email.TLSModeSTARTTLS,
		Authentication: email.AuthenticationPlain,
		Username:       "mailer@example.com",
		Password:       &password,
		FromAddress:    "mailer@example.com",
	}
	if overrides != nil {
		overrides(&req)
	}
	return req
}

func TestServiceConfigure(t *testing.T) {
	t.Run("failing verify does not save and reports the cause", func(t *testing.T) {
		store := &fakeStore{}
		cause := errors.New("wrong password")
		sender := &fakeSender{verifyErr: cause}
		svc := service.New(store, sender)

		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(nil))
		if !errors.Is(err, email.ErrVerificationFailed) {
			t.Fatalf("err = %v, want email.ErrVerificationFailed", err)
		}
		if err == nil || !strings.Contains(err.Error(), cause.Error()) {
			t.Errorf("err %v does not carry the cause text %q", err, cause.Error())
		}
		if store.saveCalls != 0 {
			t.Errorf("save calls = %d, want 0", store.saveCalls)
		}
	})

	t.Run("a failed edit retains the previous working configuration", func(t *testing.T) {
		working := service.SMTPConfiguration{
			Host: "smtp.example.com", Port: 587,
			TLSMode: email.TLSModeSTARTTLS, Authentication: email.AuthenticationPlain,
			Username: "mailer@example.com", Password: "old-secret", FromAddress: "mailer@example.com",
		}
		store := &fakeStore{cfg: &working}
		sender := &fakeSender{verifyErr: errors.New("wrong password")}
		svc := service.New(store, sender)

		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			bad := "wrong-secret"
			r.Password = &bad
		}))
		if !errors.Is(err, email.ErrVerificationFailed) {
			t.Fatalf("err = %v, want email.ErrVerificationFailed", err)
		}
		if store.cfg == nil || store.cfg.Password != "old-secret" {
			t.Errorf("stored configuration changed after a failed edit: %+v", store.cfg)
		}
	})

	t.Run("successful configure saves the normalized candidate", func(t *testing.T) {
		store := &fakeStore{}
		sender := &fakeSender{}
		svc := service.New(store, sender)

		settings, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.FromAddress = "Mailer@Example.com"
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if settings.Configuration == nil || settings.Configuration.FromAddress != "mailer@example.com" {
			t.Errorf("settings = %+v, want lowercased fromAddress", settings.Configuration)
		}
		if store.cfg == nil || store.cfg.Password != "s3cret-value" {
			t.Errorf("stored configuration = %+v", store.cfg)
		}
		if settings.Configuration.PasswordConfigured != true {
			t.Errorf("PasswordConfigured = %v, want true", settings.Configuration.PasswordConfigured)
		}
	})

	t.Run("omitted password on edit reuses the stored secret", func(t *testing.T) {
		store := &fakeStore{cfg: &service.SMTPConfiguration{
			Host: "smtp.example.com", Port: 587,
			TLSMode: email.TLSModeSTARTTLS, Authentication: email.AuthenticationPlain,
			Username: "mailer@example.com", Password: "existing-secret", FromAddress: "mailer@example.com",
		}}
		sender := &fakeSender{}
		svc := service.New(store, sender)

		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.Password = nil
			r.Port = 465
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sender.verifiedWith) != 1 || sender.verifiedWith[0].Password != "existing-secret" {
			t.Errorf("verify was not called with the retained secret: %+v", sender.verifiedWith)
		}
		if store.cfg.Password != "existing-secret" || store.cfg.Port != 465 {
			t.Errorf("stored configuration = %+v", store.cfg)
		}
	})

	t.Run("first configure with an omitted password is rejected without a network call", func(t *testing.T) {
		store := &fakeStore{}
		sender := &fakeSender{}
		svc := service.New(store, sender)

		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.Password = nil
		}))
		if !errors.Is(err, email.ErrInvalidConfiguration) {
			t.Fatalf("err = %v, want email.ErrInvalidConfiguration", err)
		}
		if store.saveCalls != 0 || len(sender.verifiedWith) != 0 {
			t.Error("a rejected configure attempt reached the network or the store")
		}
	})

	t.Run("an explicitly empty password is rejected for authenticated mode", func(t *testing.T) {
		store := &fakeStore{cfg: &service.SMTPConfiguration{
			Host: "smtp.example.com", Port: 587, TLSMode: email.TLSModeSTARTTLS,
			Authentication: email.AuthenticationPlain, Username: "mailer@example.com",
			Password: "existing-secret", FromAddress: "mailer@example.com",
		}}
		svc := service.New(store, &fakeSender{})

		empty := ""
		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.Password = &empty
		}))
		if !errors.Is(err, email.ErrInvalidConfiguration) {
			t.Fatalf("err = %v, want email.ErrInvalidConfiguration", err)
		}
	})

	t.Run("switching to no authentication clears credentials", func(t *testing.T) {
		store := &fakeStore{cfg: &service.SMTPConfiguration{
			Host: "relay.internal", Port: 587, TLSMode: email.TLSModeSTARTTLS,
			Authentication: email.AuthenticationPlain, Username: "mailer@example.com",
			Password: "existing-secret", FromAddress: "mailer@example.com",
		}}
		svc := service.New(store, &fakeSender{})

		settings, err := svc.Configure(context.Background(), admin, service.ConfigureRequest{
			Host: "relay.internal", Port: 25,
			TLSMode: email.TLSModeNone, Authentication: email.AuthenticationNone,
			FromAddress: "noreply@example.com",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if settings.Configuration.PasswordConfigured {
			t.Error("PasswordConfigured = true after switching to no authentication")
		}
		if store.cfg.Username != "" || store.cfg.Password != "" {
			t.Errorf("stored configuration retained credentials: %+v", store.cfg)
		}
	})

	t.Run("plaintext with authentication is rejected before dialing", func(t *testing.T) {
		sender := &fakeSender{}
		svc := service.New(&fakeStore{}, sender)

		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.TLSMode = email.TLSModeNone
		}))
		if !errors.Is(err, email.ErrInvalidConfiguration) {
			t.Fatalf("err = %v, want email.ErrInvalidConfiguration", err)
		}
		if len(sender.verifiedWith) != 0 {
			t.Error("plaintext + authentication reached the network")
		}
	})

	t.Run("invalid host is rejected", func(t *testing.T) {
		svc := service.New(&fakeStore{}, &fakeSender{})
		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.Host = "https://smtp.example.com/path"
		}))
		if !errors.Is(err, email.ErrInvalidConfiguration) {
			t.Fatalf("err = %v, want email.ErrInvalidConfiguration", err)
		}
	})

	t.Run("out-of-range port is rejected", func(t *testing.T) {
		svc := service.New(&fakeStore{}, &fakeSender{})
		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.Port = 0
		}))
		if !errors.Is(err, email.ErrInvalidConfiguration) {
			t.Fatalf("err = %v, want email.ErrInvalidConfiguration", err)
		}
	})
}

func TestServiceSendTest(t *testing.T) {
	t.Run("empty store returns email.ErrNotConfigured", func(t *testing.T) {
		svc := service.New(&fakeStore{}, &fakeSender{})
		if err := svc.SendTest(context.Background(), admin, "to@example.com"); !errors.Is(err, email.ErrNotConfigured) {
			t.Fatalf("err = %v, want email.ErrNotConfigured", err)
		}
	})

	t.Run("passes recipient through and uses the stored configuration", func(t *testing.T) {
		store := &fakeStore{cfg: &service.SMTPConfiguration{
			Host: "smtp.example.com", Port: 587, TLSMode: email.TLSModeSTARTTLS,
			Authentication: email.AuthenticationPlain, Username: "mailer@example.com",
			Password: "s3cret-value", FromAddress: "sender@example.com",
		}}
		sender := &fakeSender{}
		svc := service.New(store, sender)

		if err := svc.SendTest(context.Background(), admin, "recipient@example.com"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sender.sentMessages) != 1 || sender.sentMessages[0].To != "recipient@example.com" {
			t.Errorf("sent messages = %+v", sender.sentMessages)
		}
		if len(sender.sentTo) != 1 || sender.sentTo[0].FromAddress != "sender@example.com" {
			t.Errorf("sender received wrong configuration: %+v", sender.sentTo)
		}
	})
}

func TestServiceSettings(t *testing.T) {
	svc := service.New(&fakeStore{}, &fakeSender{})
	settings, err := svc.Settings(context.Background(), admin)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if settings.Configuration != nil {
		t.Errorf("settings = %+v, want a nil Configuration", settings)
	}
}

func TestServiceNilStore(t *testing.T) {
	svc := service.New(nil, nil)

	if _, err := svc.Settings(context.Background(), admin); !errors.Is(err, email.ErrNotConfigured) {
		t.Errorf("Settings err = %v, want email.ErrNotConfigured", err)
	}
	if _, err := svc.Configure(context.Background(), admin, authenticatedRequest(nil)); !errors.Is(err, email.ErrNotConfigured) {
		t.Errorf("Configure err = %v, want email.ErrNotConfigured", err)
	}
	if err := svc.SendTest(context.Background(), admin, "to@example.com"); !errors.Is(err, email.ErrNotConfigured) {
		t.Errorf("SendTest err = %v, want email.ErrNotConfigured", err)
	}
	// With no store there is nothing to remove, so disabling succeeds.
	if err := svc.Disable(context.Background(), admin); err != nil {
		t.Errorf("Disable err = %v, want nil", err)
	}
}

// admin is an administrator caller.
var admin = coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}

func TestServiceRefusesCallersWhoAreNotAdministrators(t *testing.T) {
	store := &fakeStore{}
	sender := &fakeSender{}
	svc := service.New(store, sender)
	member := coreaccess.Caller{Email: "member@example.com"}
	ctx := context.Background()

	if _, err := svc.Settings(ctx, member); !errors.Is(err, email.ErrAdminRequired) {
		t.Errorf("Settings err = %v, want ErrAdminRequired", err)
	}
	if _, err := svc.Configure(ctx, member, authenticatedRequest(nil)); !errors.Is(err, email.ErrAdminRequired) {
		t.Errorf("Configure err = %v, want ErrAdminRequired", err)
	}
	if err := svc.SendTest(ctx, member, "to@example.com"); !errors.Is(err, email.ErrAdminRequired) {
		t.Errorf("SendTest err = %v, want ErrAdminRequired", err)
	}
	if err := svc.Disable(ctx, member); !errors.Is(err, email.ErrAdminRequired) {
		t.Errorf("Disable err = %v, want ErrAdminRequired", err)
	}
	if store.saveCalls != 0 || len(sender.verifiedWith) != 0 || len(sender.sentMessages) != 0 {
		t.Error("a refused call reached the store or the SMTP server")
	}
}

// Unrecognized modes are reported as such, before the configuration is even
// looked at, as the API always has.
func TestConfigureRejectsUnrecognizedModesFirst(t *testing.T) {
	svc := service.New(nil, nil)
	if _, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
		r.TLSMode = "wrapped-in-magic"
	})); !errors.Is(err, email.ErrUnrecognizedTLSMode) {
		t.Errorf("err = %v, want ErrUnrecognizedTLSMode", err)
	}
	if _, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
		r.Authentication = "kerberos"
	})); !errors.Is(err, email.ErrUnrecognizedAuthentication) {
		t.Errorf("err = %v, want ErrUnrecognizedAuthentication", err)
	}
}

func TestConfigureValidatesTheHost(t *testing.T) {
	for host, valid := range map[string]bool{
		"smtp.example.com":               true,
		"  smtp.example.com  ":           true,
		"192.0.2.10":                     true,
		"2001:db8::1":                    true,
		"[2001:db8::1]":                  true,
		"":                               false,
		"https://smtp.example.com":       false,
		"smtp.example.com:587":           false,
		"smtp example.com":               false,
		"user@smtp.example.com":          false,
		"smtp.example.com/path":          false,
		"[192.0.2.10]":                   false,
		"-bad.example.com":               false,
		"smtp..example.com":              false,
		strings.Repeat("a", 64) + ".com": false,
	} {
		svc := service.New(&fakeStore{}, &fakeSender{})
		_, err := svc.Configure(context.Background(), admin, authenticatedRequest(func(r *service.ConfigureRequest) {
			r.Host = host
		}))
		switch {
		case valid && err != nil:
			t.Errorf("host %q: err = %v, want it accepted", host, err)
		case !valid && !errors.Is(err, email.ErrInvalidConfiguration):
			t.Errorf("host %q: err = %v, want ErrInvalidConfiguration", host, err)
		}
	}
}
