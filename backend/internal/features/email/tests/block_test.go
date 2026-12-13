package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

// buildWith composes a mail to one recipient with the blocks add puts in and
// returns the message it renders.
func buildWith(t *testing.T, add func(*service.Mail) *service.Mail) (service.Message, error) {
	t.Helper()
	mailer, _ := configuredMailer(nil)
	messages, err := add(mailer.Mail().To("to@example.com").Subject("Subject")).Build(context.Background())
	if err != nil {
		return service.Message{}, err
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(messages))
	}
	return messages[0], nil
}

func TestBlocksEscapeHTML(t *testing.T) {
	payload := `<script>alert('x')</script>`
	blocks := map[string]func(*service.Mail) *service.Mail{
		"heading": func(m *service.Mail) *service.Mail { return m.Heading(payload) },
		"text":    func(m *service.Mail) *service.Mail { return m.Text(payload) },
		"button":  func(m *service.Mail) *service.Mail { return m.Button(payload, "https://example.com/"+payload) },
		"list":    func(m *service.Mail) *service.Mail { return m.List(payload) },
		"kv":      func(m *service.Mail) *service.Mail { return m.KeyValues([2]string{payload, payload}) },
		"code":    func(m *service.Mail) *service.Mail { return m.Code(payload) },
		"note":    func(m *service.Mail) *service.Mail { return m.Note(payload) },
	}
	for name, add := range blocks {
		t.Run(name, func(t *testing.T) {
			msg, err := buildWith(t, add)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(msg.HTMLBody, "<script>") {
				t.Errorf("%s html contains an unescaped <script>: %s", name, msg.HTMLBody)
			}
			if !strings.Contains(msg.HTMLBody, "&lt;script&gt;") {
				t.Errorf("%s html does not contain the escaped payload: %s", name, msg.HTMLBody)
			}
		})
	}
}

func TestBlocksCarryTheSameContentAsText(t *testing.T) {
	cases := []struct {
		name string
		add  func(*service.Mail) *service.Mail
		want []string
	}{
		{"heading", func(m *service.Mail) *service.Mail { return m.Heading("Run finished") }, []string{"Run finished"}},
		{"text", func(m *service.Mail) *service.Mail { return m.Text("The run you started has finished.") }, []string{"The run you started has finished."}},
		{"button", func(m *service.Mail) *service.Mail { return m.Button("Open the run", "https://example.com/runs/1") }, []string{"Open the run", "https://example.com/runs/1"}},
		{"list", func(m *service.Mail) *service.Mail { return m.List("first", "second") }, []string{"- first", "- second"}},
		{"kv", func(m *service.Mail) *service.Mail { return m.KeyValues([2]string{"Project", "remote"}) }, []string{"Project: remote"}},
		{"code", func(m *service.Mail) *service.Mail { return m.Code("482913") }, []string{"482913"}},
		{"note", func(m *service.Mail) *service.Mail { return m.Note("This code expires in 10 minutes.") }, []string{"This code expires in 10 minutes."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg, err := buildWith(t, tc.add)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(msg.Body, want) {
					t.Errorf("text part = %q, want it to contain %q", msg.Body, want)
				}
			}
		})
	}
}

func TestDividerHasNoText(t *testing.T) {
	msg, err := buildWith(t, func(m *service.Mail) *service.Mail { return m.Heading("One").Divider().Text("Two") })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg.Body, "One\n\nTwo") {
		t.Errorf("text part = %q, want the divider skipped in the plain-text part", msg.Body)
	}
	if !strings.Contains(msg.HTMLBody, "background-color:#e5e7eb") {
		t.Error("divider html does not draw a rule")
	}
}

func TestButtonURLMustBeAbsoluteHTTP(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"https", "https://example.com/reset?token=abc", false},
		{"http", "http://localhost:8080/runs/1", false},
		{"javascript", "javascript:alert(1)", true},
		{"data", "data:text/html,<script>alert(1)</script>", true},
		{"relative", "/runs/1", true},
		{"scheme only", "https://", true},
		{"empty", "   ", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg, err := buildWith(t, func(m *service.Mail) *service.Mail { return m.Text("Body").Button("Open", tc.in) })
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Button(%q) built, want an error", tc.in)
				}
				if !errors.Is(err, email.ErrIncompleteMail) {
					t.Errorf("err = %v, want email.ErrIncompleteMail", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Button(%q) returned %v, want no error", tc.in, err)
			}
			if !strings.Contains(msg.Body, "Open: "+tc.in) {
				t.Errorf("text part = %q, want the URL %q unchanged", msg.Body, tc.in)
			}
		})
	}
}

func TestBlocksAreSpacedAllButTheLast(t *testing.T) {
	msg, err := buildWith(t, func(m *service.Mail) *service.Mail { return m.Heading("One").Text("Two") })
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(msg.HTMLBody, email.BlockGap); got != 1 {
		t.Errorf("block gaps = %d, want 1 (every block but the last)", got)
	}
	if want := "One\n\nTwo"; !strings.Contains(msg.Body, want) {
		t.Errorf("text body = %q, want it to contain %q", msg.Body, want)
	}
	if !strings.Contains(msg.Body, email.TextFooter) {
		t.Errorf("text body = %q, want it to carry the footer attribution", msg.Body)
	}
	if !strings.Contains(msg.HTMLBody, "Sent by Remote") {
		t.Error("html body is not wrapped in the branded shell")
	}
}
