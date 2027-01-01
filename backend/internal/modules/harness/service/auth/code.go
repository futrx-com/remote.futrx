package auth

// CodeService owns a single interactive CLI authorization-code login process.
// Providers supply command details, credential detection, and error wording via
// CodeConfig; this package owns only the shared PTY and session lifecycle.

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// CodeLoginState tracks an interactive authorization-code handshake.
type CodeLoginState struct {
	Active       bool             `json:"active"`
	AuthURL      string           `json:"authUrl,omitempty"`
	PlanPrompt   *LoginPlanPrompt `json:"planPrompt,omitempty"`
	AwaitingCode bool             `json:"awaitingCode,omitempty"`
	StartedAt    int64            `json:"startedAt,omitempty"`
	Completed    bool             `json:"completed,omitempty"`
	Error        string           `json:"error,omitempty"`
}

// LoginPlanPrompt offers a numbered list for this login only.
type LoginPlanPrompt struct {
	ID    string   `json:"id"`
	Plans []string `json:"plans"`
}

// LoginPlanSelection identifies a prompt and a one-based plan number.
type LoginPlanSelection struct {
	PromptID string `json:"promptId"`
	Number   int    `json:"number"`
}

// CodeStatus is the streamed credential and login snapshot.
type CodeStatus struct {
	Authenticated bool           `json:"authenticated"`
	Login         CodeLoginState `json:"login,omitempty"`
}

// CodeStartResult reports the authorization URL found in CLI output. Resumed
// is true when Start reused an already-running login session.
type CodeStartResult struct {
	URL     string
	Resumed bool
}

// CodeErrorFormatters preserves provider-facing error wording while keeping
// process management provider-neutral. Output arguments have already been
// truncated to CodeConfig.OutputLimit bytes.
type CodeErrorFormatters struct {
	PTYStart           func(error) error
	URLReadTimeout     func(time.Duration, string) error
	ExitBeforeURL      func(error, string) error
	WriteCode          func(error) error
	ExitTimeout        func(time.Duration, string) error
	Exit               func(error, string) error
	MissingCredentials func(string) error
}

// CodeConfig supplies all provider policy around the shared authorization-code
// lifecycle. Providers should set the three sentinel errors when callers rely
// on errors.Is or direct error comparison.
type CodeConfig struct {
	Command string
	Args    []string
	Env     func([]string) []string
	// Launcher runs the login command on a pseudo-terminal.
	Launcher Launcher

	// ReadPlans optionally recognizes a complete plan prompt after the code.
	ReadPlans      func(output string) []string
	URLPattern     *regexp.Regexp
	LoginTimeout   time.Duration
	URLReadTimeout time.Duration
	ExitTimeout    time.Duration
	OutputLimit    int

	Authenticated func() bool
	NotFound      error
	CodeRequired  error
	NoSession     error
	Errors        CodeErrorFormatters

	// ResolveCompletion optionally takes over the outcome once the login
	// command exits after a submitted code. output is the cleaned tail of
	// the command's output. Returning handled=false keeps the default
	// exit-status and credential checks.
	ResolveCompletion func(exitErr error, output string) (handled bool, err error)
}

// CodeService owns one provider's interactive authorization-code process and
// streams status snapshots to subscribers.
type CodeService struct {
	config CodeConfig

	mu      sync.Mutex
	session *codeLoginSession
	state   CodeLoginState
	subs    subscribers[CodeStatus]
}

// codeLoginSession is one CLI login running on a pseudo-terminal: its process,
// collected output and authorization URL, exit error, and whether Remote
// cancelled it. done closes when the command exits; mu guards the fields after
// it.
type codeLoginSession struct {
	terminal  Terminal
	startedAt time.Time
	cancel    context.CancelFunc
	done      chan struct{}
	// outputDone closes once the PTY reader has stopped.
	outputDone chan struct{}
	// planReady is set during the code submission and closed when the
	// prompt is published. The owning CodeService's mutex guards it.
	planReady chan struct{}

	mu      sync.Mutex
	url     string
	code    string
	output  strings.Builder
	exitErr error
	// cancelled marks a session stopped by Remote, whose exit is not a
	// login result.
	cancelled bool

	finishOnce sync.Once
	finishErr  error
}

// NewCodeService creates a provider-neutral authorization-code service.
func NewCodeService(config CodeConfig) *CodeService {
	config.Args = append([]string(nil), config.Args...)
	if config.OutputLimit <= 0 {
		config.OutputLimit = defaultCodeOutputLimit
	}
	return &CodeService{
		config: config,
	}
}

// Authenticated reports whether the provider's credentials are present, using
// the configured check. It is false when none is configured.
func (s *CodeService) Authenticated() bool {
	if s.config.Authenticated == nil {
		return false
	}
	return s.config.Authenticated()
}

// IsInputError reports whether err represents invalid caller input or a
// missing interactive session, rather than an internal login failure.
func (s *CodeService) IsInputError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrLoginInput) || errors.Is(err, ErrLoginPlan) ||
		(s.config.CodeRequired != nil && errors.Is(err, s.config.CodeRequired)) ||
		(s.config.NoSession != nil && errors.Is(err, s.config.NoSession))
}

// Status returns the current credential and login snapshot.
func (s *CodeService) Status() CodeStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

// statusLocked returns the current credential and login snapshot. The caller
// must hold s.mu.
func (s *CodeService) statusLocked() CodeStatus {
	return CodeStatus{Authenticated: s.Authenticated(), Login: s.state}
}

// Subscribe registers a status channel and immediately delivers the current
// snapshot. The returned function unsubscribes and closes the channel.
func (s *CodeService) Subscribe() (<-chan CodeStatus, func()) {
	return s.subs.subscribe(&s.mu, codeSubscriptionBuffer, s.statusLocked)
}

// Broadcast pushes the current status to every subscriber.
func (s *CodeService) Broadcast() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broadcastLocked()
}

// broadcastLocked sends the current status to every subscriber, dropping and
// closing any whose buffer is full. The caller must hold s.mu.
func (s *CodeService) broadcastLocked() {
	s.subs.broadcast(s.statusLocked())
}

// setStateLocked replaces the login state and broadcasts the new status. The
// caller must hold s.mu.
func (s *CodeService) setStateLocked(state CodeLoginState) {
	s.state = state
	s.broadcastLocked()
}

// setState replaces the login state and broadcasts the new status, taking s.mu.
func (s *CodeService) setState(state CodeLoginState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setStateLocked(state)
}

// Start begins an interactive login, waits for its authorization URL, and
// resumes the existing session when one is already running.
func (s *CodeService) Start(ctx context.Context) (CodeStartResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.Lock()
	if s.session != nil {
		select {
		case <-s.session.done:
			s.session = nil
		default:
			result := CodeStartResult{URL: s.session.URL(), Resumed: true}
			s.mu.Unlock()
			return result, nil
		}
	}

	if !s.config.Launcher.Installed(s.config.Command) {
		notFound := s.config.NotFound
		if notFound == nil {
			notFound = fmt.Errorf("%s CLI not found on PATH", s.config.Command)
		}
		s.setStateLocked(CodeLoginState{Error: notFound.Error()})
		s.mu.Unlock()
		return CodeStartResult{}, notFound
	}

	loginCtx, cancel := context.WithTimeout(context.Background(), s.config.LoginTimeout)
	terminal, err := s.config.Launcher.StartTerminal(loginCtx, Command{
		Name: s.config.Command,
		Args: s.config.Args,
		Env:  s.config.Env,
	})
	if err != nil {
		cancel()
		err = s.formatPTYStartError(err)
		s.setStateLocked(CodeLoginState{Error: err.Error()})
		s.mu.Unlock()
		return CodeStartResult{}, err
	}

	sess := &codeLoginSession{
		terminal:   terminal,
		startedAt:  time.Now(),
		cancel:     cancel,
		done:       make(chan struct{}),
		outputDone: make(chan struct{}),
	}
	s.session = sess
	s.setStateLocked(CodeLoginState{Active: true, StartedAt: sess.startedAt.Unix()})
	s.mu.Unlock()

	urlFound := make(chan string, 1)
	go s.readLoginOutput(sess, urlFound)
	go waitForCodeLoginExit(sess)

	select {
	case url := <-urlFound:
		s.setState(CodeLoginState{
			Active:       true,
			AuthURL:      url,
			AwaitingCode: true,
			StartedAt:    sess.startedAt.Unix(),
		})
		// The CLI can also finish without a pasted code, for example when
		// the browser it opened completes the login through its local
		// callback. Resolve that exit as soon as it happens.
		go func() {
			<-sess.done
			_ = s.finish(sess)
		}()
		return CodeStartResult{URL: url}, nil
	case <-time.After(s.config.URLReadTimeout):
		cancel()
		s.clear(sess)
		err := s.formatURLReadTimeoutError(s.config.URLReadTimeout, s.output(sess))
		s.setState(CodeLoginState{Error: err.Error()})
		return CodeStartResult{}, err
	case <-sess.done:
		s.clear(sess)
		err := s.formatExitBeforeURLError(sess.ExitErr(), s.output(sess))
		s.setState(CodeLoginState{Error: err.Error()})
		return CodeStartResult{}, err
	case <-ctx.Done():
		cancel()
		s.clear(sess)
		s.setState(CodeLoginState{Error: ctx.Err().Error()})
		return CodeStartResult{}, ctx.Err()
	}
}

// SubmitCode sends one authorization code and waits for completion or a
// plan prompt. Extra input lines could answer a subsequent prompt.
func (s *CodeService) SubmitCode(ctx context.Context, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		if s.config.CodeRequired != nil {
			return s.config.CodeRequired
		}
		return errors.New("code is required")
	}
	if strings.IndexFunc(code, unicode.IsControl) >= 0 {
		return ErrLoginInput
	}

	s.mu.Lock()
	sess := s.session
	if sess == nil {
		completed := s.state.Completed
		s.mu.Unlock()
		if completed {
			// The CLI already finished on its own; the code is not needed.
			return nil
		}
		if s.config.NoSession != nil {
			return s.config.NoSession
		}
		return errors.New("no login session in progress")
	}

	if !s.state.AwaitingCode {
		s.mu.Unlock()
		return ErrLoginInput
	}
	var planReady chan struct{}
	if s.config.ReadPlans != nil {
		planReady = make(chan struct{})
		sess.planReady = planReady
		sess.mu.Lock()
		sess.code = code
		sess.mu.Unlock()
	}
	s.setStateLocked(CodeLoginState{Active: true, StartedAt: sess.startedAt.Unix()})
	s.mu.Unlock()
	return s.sendInput(ctx, sess, code, planReady)
}

// SubmitPlan reserves the current prompt before writing, so two clients
// cannot answer it twice. Only a validated number reaches the CLI.
func (s *CodeService) SubmitPlan(ctx context.Context, plan LoginPlanSelection) error {
	s.mu.Lock()
	sess, prompt := s.session, s.state.PlanPrompt
	if sess == nil || prompt == nil || prompt.ID != plan.PromptID || plan.Number < 1 || plan.Number > len(prompt.Plans) {
		s.mu.Unlock()
		return ErrLoginPlan
	}
	s.setStateLocked(CodeLoginState{Active: true, StartedAt: sess.startedAt.Unix()})
	s.mu.Unlock()
	return s.sendInput(ctx, sess, strconv.Itoa(plan.Number), nil)
}

// sendInput waits for the CLI to exit or request another input. The overall
// login timeout still applies while the user is choosing a plan.
func (s *CodeService) sendInput(ctx context.Context, sess *codeLoginSession, input string, planReady <-chan struct{}) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-sess.done:
		return s.finish(sess)
	default:
	}
	if _, err := io.WriteString(sess.terminal, input+"\r"); err != nil {
		select {
		case <-sess.done:
			return s.finish(sess)
		case <-time.After(codeOutputDrainWait):
		}
		err = s.formatWriteCodeError(err)
		s.setState(CodeLoginState{Error: err.Error()})
		return err
	}

	select {
	case <-sess.done:
	case <-planReady:
		return nil
	case <-time.After(s.config.ExitTimeout):
		sess.MarkCancelled()
		sess.cancel()
		<-sess.done
		s.clear(sess)
		err := s.formatExitTimeoutError(s.config.ExitTimeout, s.output(sess))
		s.setState(CodeLoginState{Error: err.Error()})
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
	return s.finish(sess)
}

// finish resolves an exited session exactly once, whether the exit followed
// a pasted code or happened on its own, and returns the shared result.
func (s *CodeService) finish(sess *codeLoginSession) error {
	if sess.Cancelled() {
		return context.Canceled
	}
	sess.finishOnce.Do(func() {
		sess.finishErr = s.resolveExit(sess)
	})
	return sess.finishErr
}

// resolveExit decides the outcome of an exited session and publishes it as the
// login state. After waiting briefly for the last output, it lets
// ResolveCompletion decide when that handles the exit; otherwise an exit error
// other than context.Canceled, or an exit that left no credentials, fails the
// login.
func (s *CodeService) resolveExit(sess *codeLoginSession) error {
	select {
	case <-sess.outputDone:
	case <-time.After(codeOutputDrainWait):
	}
	output := s.output(sess)
	exitErr := sess.ExitErr()
	s.clear(sess)

	if s.config.ResolveCompletion != nil {
		tail := OutputTail(sess.Output(), completionOutputLimit)
		if handled, err := s.config.ResolveCompletion(exitErr, tail); handled {
			if err != nil {
				s.setState(CodeLoginState{Error: err.Error()})
				return err
			}
			s.setState(CodeLoginState{Completed: true})
			return nil
		}
	}
	if exitErr != nil && !errors.Is(exitErr, context.Canceled) {
		err := s.formatExitError(exitErr, output)
		s.setState(CodeLoginState{Error: err.Error()})
		return err
	}
	if !s.Authenticated() {
		err := s.formatMissingCredentialsError(output)
		s.setState(CodeLoginState{Error: err.Error()})
		return err
	}
	s.setState(CodeLoginState{Completed: true})
	return nil
}

// Cancel stops the active session and clears its login state.
func (s *CodeService) Cancel(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	sess := s.current()
	if sess == nil {
		return nil
	}
	sess.MarkCancelled()
	sess.cancel()

	select {
	case <-sess.done:
		s.clear(sess)
		s.setState(CodeLoginState{})
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// current returns the running login session, or nil when there is none.
func (s *CodeService) current() *codeLoginSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.session
}

// clear forgets sess as the running session, unless a newer session has already
// replaced it.
func (s *CodeService) clear(sess *codeLoginSession) {
	s.mu.Lock()
	if s.session == sess {
		s.session = nil
	}
	s.mu.Unlock()
}

// readLoginOutput collects the session's terminal output until a read fails,
// and sends the first authorization URL it finds to urlFound without blocking.
// A URL at the very end of a read waits for more output, since it may be cut
// off. On return it closes the terminal and then outputDone.
func (s *CodeService) readLoginOutput(sess *codeLoginSession, urlFound chan<- string) {
	defer close(sess.outputDone)
	defer func() { _ = sess.terminal.Close() }()

	reader := bufio.NewReader(sess.terminal)
	buf := make([]byte, 4096)
	for {
		n, readErr := reader.Read(buf)
		output := sess.AppendOutput(string(buf[:n]))
		if sess.URL() == "" && s.config.URLPattern != nil {
			// A PTY read can end in the middle of the query string.
			if loc := s.config.URLPattern.FindStringIndex(output); loc != nil && (loc[1] < len(output) || readErr != nil) {
				match := output[loc[0]:loc[1]]
				sess.SetURL(match)
				select {
				case urlFound <- match:
				default:
				}
			}
		}
		if s.config.ReadPlans != nil && sess.URL() != "" {
			s.offerPlans(sess, output)
		}
		if readErr != nil {
			return
		}
	}
}

// offerPlans publishes the pending menu even if the submitting HTTP client
// disconnected. Only that session's first complete prompt wakes the caller.
func (s *CodeService) offerPlans(sess *codeLoginSession, output string) {
	plans := s.config.ReadPlans(terminalControlRE.ReplaceAllString(output, ""))
	if len(plans) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != sess || sess.planReady == nil || sess.Cancelled() {
		return
	}
	s.setStateLocked(CodeLoginState{
		Active: true, StartedAt: sess.startedAt.Unix(),
		PlanPrompt: &LoginPlanPrompt{ID: rand.Text(), Plans: plans},
	})
	close(sess.planReady)
	sess.planReady = nil
}

// waitForCodeLoginExit waits for the session's command to exit, records its
// exit error, and closes sess.done.
func waitForCodeLoginExit(sess *codeLoginSession) {
	sess.SetExitErr(sess.terminal.Wait())
	close(sess.done)
}

// output returns the session's output so far, cut to the configured OutputLimit
// for error messages.
func (s *CodeService) output(sess *codeLoginSession) string {
	return truncateCodeOutput(sess.Output(), s.config.OutputLimit)
}

// formatPTYStartError builds the error for a login command that could not start
// on a pseudo-terminal, using the provider's formatter when it returns one.
func (s *CodeService) formatPTYStartError(cause error) error {
	if format := s.config.Errors.PTYStart; format != nil {
		if err := format(cause); err != nil {
			return err
		}
	}
	return fmt.Errorf("start login PTY: %w", cause)
}

// formatURLReadTimeoutError builds the error for a login command that printed
// no authorization URL within wait, using the provider's formatter when it
// returns one.
func (s *CodeService) formatURLReadTimeoutError(wait time.Duration, output string) error {
	if format := s.config.Errors.URLReadTimeout; format != nil {
		if err := format(wait, output); err != nil {
			return err
		}
	}
	return fmt.Errorf("did not see authorization URL within %s; output: %s", wait, output)
}

// formatExitBeforeURLError builds the error for a login command that exited
// before printing an authorization URL, using the provider's formatter when it
// returns one.
func (s *CodeService) formatExitBeforeURLError(cause error, output string) error {
	if format := s.config.Errors.ExitBeforeURL; format != nil {
		if err := format(cause, output); err != nil {
			return err
		}
	}
	if cause != nil {
		return fmt.Errorf("login command exited before printing authorization URL (%v); output: %s", cause, output)
	}
	return fmt.Errorf("login command exited before printing authorization URL; output: %s", output)
}

// formatWriteCodeError builds the error for a pasted code that could not be
// written to the login command, using the provider's formatter when it returns
// one.
func (s *CodeService) formatWriteCodeError(cause error) error {
	if format := s.config.Errors.WriteCode; format != nil {
		if err := format(cause); err != nil {
			return err
		}
	}
	return fmt.Errorf("write authorization code to login command: %w", cause)
}

// formatExitTimeoutError builds the error for a login command that did not exit
// within wait after the code was pasted, using the provider's formatter when it
// returns one.
func (s *CodeService) formatExitTimeoutError(wait time.Duration, output string) error {
	if format := s.config.Errors.ExitTimeout; format != nil {
		if err := format(wait, output); err != nil {
			return err
		}
	}
	return fmt.Errorf("login command did not exit within %s after code paste; output: %s", wait, output)
}

// formatExitError builds the error for a login command that exited with an
// error, using the provider's formatter when it returns one.
func (s *CodeService) formatExitError(cause error, output string) error {
	if format := s.config.Errors.Exit; format != nil {
		if err := format(cause, output); err != nil {
			return err
		}
	}
	return fmt.Errorf("login command exited with error: %w; output: %s", cause, output)
}

// formatMissingCredentialsError builds the error for a login command that
// exited cleanly without leaving credentials, using the provider's formatter
// when it returns one.
func (s *CodeService) formatMissingCredentialsError(output string) error {
	if format := s.config.Errors.MissingCredentials; format != nil {
		if err := format(output); err != nil {
			return err
		}
	}
	return fmt.Errorf("login command exited cleanly but credentials were not found; output: %s", output)
}

// AppendOutput adds chunk to the collected output and returns all output so
// far.
func (s *codeLoginSession) AppendOutput(chunk string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.output.WriteString(chunk)
	return s.output.String()
}

// Output returns diagnostic output. A plan-capable CLI can echo the
// authorization code immediately before a failed plan selection.
func (s *codeLoginSession) Output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	output := s.output.String()
	if s.code != "" {
		output = strings.ReplaceAll(output, s.url, "[sign-in link]")
		output = strings.ReplaceAll(output, s.code, "[code]")
	}
	return output
}

// URL returns the authorization URL found in the output, or "" before one is
// found.
func (s *codeLoginSession) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url
}

// SetURL records the authorization URL found in the output.
func (s *codeLoginSession) SetURL(url string) {
	s.mu.Lock()
	s.url = url
	s.mu.Unlock()
}

// MarkCancelled records that Remote stopped the session, so its exit is not
// treated as a login result.
func (s *codeLoginSession) MarkCancelled() {
	s.mu.Lock()
	s.cancelled = true
	s.mu.Unlock()
}

// Cancelled reports whether Remote stopped the session.
func (s *codeLoginSession) Cancelled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancelled
}

// ExitErr returns the command's exit error, which is nil while it runs or after
// a clean exit.
func (s *codeLoginSession) ExitErr() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitErr
}

// SetExitErr records the command's exit error.
func (s *codeLoginSession) SetExitErr(err error) {
	s.mu.Lock()
	s.exitErr = err
	s.mu.Unlock()
}

// truncateCodeOutput keeps the first limit bytes of output and marks a cut with
// "...". It cuts at a byte, so it may split a multi-byte character.
func truncateCodeOutput(output string, limit int) string {
	if len(output) <= limit {
		return output
	}
	return output[:limit] + "..."
}
