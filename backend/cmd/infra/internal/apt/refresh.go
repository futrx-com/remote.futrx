package apt

import (
	"context"
	"errors"
	"regexp"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// refresh is one `apt-get update` with the Caddy 402 recovery.
type refresh struct {
	// apt runs the commands.
	apt APT
	// args are apt-get's arguments, including "update".
	args []string
}

var (
	// caddyPaymentRequired matches APT reporting HTTP 402 from Caddy's stable
	// Cloudsmith repository.
	caddyPaymentRequired = regexp.MustCompile(`(?m)^[EW]: Failed to fetch https?://dl[.]cloudsmith[.]io/public/caddy/stable/deb/debian/\S+\s+402\s`)
	// signatureFailure matches a genuine trust problem, which must stay fatal
	// even when a 402 accompanies it.
	signatureFailure = regexp.MustCompile(`GPG error:|BADSIG|EXPKEYSIG|REVKEYSIG|NO_PUBKEY|OpenPGP signature verification failed|Clearsigned file isn.t valid`)
)

const (
	// strictErrors makes any repository failure fail the refresh.
	strictErrors = "APT::Update::Error-Mode=any"
	// recoveryNote tells the operator what the retry does.
	recoveryNote = "Caddy is already installed; Cloudsmith returned HTTP 402. Retrying APT with a temporary source view that omits only the Caddy repository. Host source files are unchanged."
	// isolationFailure explains why a 402 could not be recovered.
	isolationFailure = "Could not isolate the unavailable Caddy repository; stopping the update."
)

// run refreshes strictly and, when only Caddy's repository refused with 402
// while a working Caddy is installed, retries without it.
func (r refresh) run(ctx context.Context) error {
	strict := host.Cmd(r.apt.binary(), append([]string{"-o", strictErrors}, r.args...)...).WithEnv("LC_ALL=C")
	out, err := r.apt.Runner.Output(ctx, strict)
	if err == nil {
		r.apt.Console.Printf("%s", out)
		return nil
	}
	log := out + stderrOf(err)
	r.apt.Console.Errorf("%s", ensureNewline(log))

	// Signature errors, authentication failures, and outages of other
	// sources do not qualify. The misleading "not signed" message
	// accompanying a 402 disappears only after a fresh, strictly checked
	// refresh of the other sources.
	if !caddyPaymentRequired.MatchString(log) || !r.caddyUsable(ctx) || signatureFailure.MatchString(log) {
		return err
	}
	view, viewErr := NewSourceView(ctx, r.apt.Runner)
	if viewErr != nil || !view.Removed {
		if viewErr == nil {
			view.Close()
		}
		r.apt.Console.Errorf("%s\n", isolationFailure)
		return err
	}
	defer view.Close()
	r.apt.Console.Errorf("%s\n", recoveryNote)
	retry := append([]string{"-o", strictErrors}, view.Options()...)
	retry = append(retry, "-o", "APT::Get::List-Cleanup=false")
	return r.apt.Runner.Run(ctx, host.Cmd(r.apt.binary(), append(retry, r.args...)...).WithEnv("LC_ALL=C"))
}

// caddyUsable reports whether an installed caddy runs.
func (r refresh) caddyUsable(ctx context.Context) bool {
	if _, err := r.apt.Runner.LookPath("caddy"); err != nil {
		return false
	}
	_, err := r.apt.Runner.Output(ctx, host.Cmd("caddy", "version"))
	return err == nil
}

// stderrOf returns the captured standard error of a failed command.
func stderrOf(err error) string {
	var exit *host.ExitError
	if errors.As(err, &exit) && exit.Stderr != "" {
		return ensureNewline(exit.Stderr)
	}
	return ""
}

// ensureNewline terminates non-empty text with a newline.
func ensureNewline(text string) string {
	if text != "" && text[len(text)-1] != '\n' {
		return text + "\n"
	}
	return text
}
