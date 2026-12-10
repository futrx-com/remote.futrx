package auth

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"sync"
	"time"
)

var ansiEscapeRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// DeviceState is the provider-neutral state of a CLI device-code login.
type DeviceState struct {
	Active          bool   `json:"active"`
	VerificationURI string `json:"verificationUri,omitempty"`
	UserCode        string `json:"userCode,omitempty"`
	StartedAt       int64  `json:"startedAt,omitempty"`
	ExpiresAt       int64  `json:"expiresAt,omitempty"`
	Completed       bool   `json:"completed,omitempty"`
	Error           string `json:"error,omitempty"`
}

// DeviceCompletion describes the provider-specific result after its login command
// exits and credentials have been inspected.
type DeviceCompletion struct {
	Completed bool
	Error     string
}

// DeviceStatusBuilder captures provider credential state before the login state is
// snapshotted. This preserves the ordering of the original provider services.
type DeviceStatusBuilder[S any] func(DeviceState) S

// DeviceConfig supplies the provider-specific policy around the shared device-login
// lifecycle.
type DeviceConfig[S any] struct {
	Command string
	Args    []string
	Env     func([]string) []string
	// Launcher runs the login command.
	Launcher        Launcher
	NotFound        error
	StartErrorLabel string
	ReadyTimeout    time.Duration
	LoginTimeout    time.Duration
	LoginTTL        time.Duration
	URLPattern      *regexp.Regexp
	CodePattern     *regexp.Regexp
	Authenticated   func() bool
	BuildStatus     func() DeviceStatusBuilder[S]
	// ResolveCompletion receives the command's exit error and the cleaned
	// tail of its output, which explains a login that ended without
	// credentials.
	ResolveCompletion func(err error, output string) DeviceCompletion
}

// DeviceService owns one provider's device-code login process and streams status
// snapshots to subscribers.
type DeviceService[S any] struct {
	config DeviceConfig[S]

	mu     sync.Mutex
	device DeviceState
	cancel context.CancelFunc
	subs   map[chan S]struct{}
	output string
	// generation identifies the current login process so a replaced one
	// cannot report its exit or output as the current login's.
	generation uint64
}

// NewDeviceService creates a device-code login service that applies the
// provider policy in config.
func NewDeviceService[S any](config DeviceConfig[S]) *DeviceService[S] {
	return &DeviceService[S]{config: config, subs: map[chan S]struct{}{}}
}

// Authenticated reports whether the provider's credentials are present, using
// the configured check. It is false when none is configured.
func (s *DeviceService[S]) Authenticated() bool {
	if s.config.Authenticated == nil {
		return false
	}
	return s.config.Authenticated()
}

// Status returns the provider-specific status built from the current credential
// state and device login state.
func (s *DeviceService[S]) Status() S {
	build := s.config.BuildStatus()
	return build(s.deviceSnapshot())
}

// LoginState returns the provider-neutral device handshake state without the
// provider-specific status wrapper used by compatibility routes.
func (s *DeviceService[S]) LoginState() DeviceState {
	return s.deviceSnapshot()
}

// Subscribe registers a status channel and immediately delivers the current
// status. A subscriber whose buffer is full when a change is broadcast is
// dropped and its channel closed. The returned function unsubscribes and closes
// the channel.
func (s *DeviceService[S]) Subscribe() (<-chan S, func()) {
	ch := make(chan S, subscriptionBuffer)
	s.mu.Lock()
	if s.subs == nil {
		s.subs = map[chan S]struct{}{}
	}
	s.subs[ch] = struct{}{}
	status := s.statusLocked()
	s.mu.Unlock()
	ch <- status

	cancel := func() {
		s.mu.Lock()
		if _, ok := s.subs[ch]; ok {
			delete(s.subs, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
	return ch, cancel
}

// StartDeviceLogin starts the provider's device-code login, or returns the
// current one while it is active and unexpired; any other previous login is
// stopped and replaced. It waits until the CLI has printed both the
// verification URL and the user code, the command exits, ReadyTimeout passes,
// or ctx ends, and returns the login state at that point. The command keeps
// running in the background until it exits or LoginTimeout passes. It returns
// the NotFound error when the CLI is not installed.
func (s *DeviceService[S]) StartDeviceLogin(ctx context.Context) (DeviceState, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !s.config.Launcher.Installed(s.config.Command) {
		return DeviceState{}, s.config.NotFound
	}

	now := time.Now()

	s.mu.Lock()
	if s.device.Active && now.Unix() < s.device.ExpiresAt {
		state := s.device
		s.mu.Unlock()
		return state, nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}

	loginCtx, cancel := context.WithTimeout(context.Background(), s.config.LoginTimeout)
	reader, writer := io.Pipe()

	state := DeviceState{
		Active:    true,
		StartedAt: now.Unix(),
		ExpiresAt: now.Add(s.config.LoginTTL).Unix(),
	}
	s.device = state
	s.cancel = cancel
	s.output = ""
	s.generation++
	generation := s.generation

	ready := make(chan struct{})
	var readyOnce sync.Once
	markReady := func() {
		readyOnce.Do(func() {
			close(ready)
		})
	}

	process, err := s.config.Launcher.Start(loginCtx, Command{
		Name: s.config.Command,
		Args: s.config.Args,
		Env:  s.config.Env,
	}, writer)
	if err != nil {
		cancel()
		_ = reader.Close()
		_ = writer.Close()
		s.device = DeviceState{Error: fmt.Sprintf("start %s: %v", s.config.StartErrorLabel, err)}
		s.cancel = nil
		state = s.device
		s.broadcastLocked()
		s.mu.Unlock()
		return state, err
	}

	consumed := make(chan struct{})
	go func() {
		s.consumeDeviceLoginOutput(generation, reader, markReady)
		close(consumed)
	}()
	done := make(chan struct{})
	go func() {
		err := process.Wait()
		_ = writer.Close()
		// The final lines usually carry the CLI's own success or failure
		// message, so resolve only after they have been read.
		<-consumed
		s.finishDeviceLogin(generation, err)
		close(done)
	}()

	s.mu.Unlock()
	s.Broadcast()

	select {
	case <-ready:
		return s.deviceSnapshot(), nil
	case <-done:
		return s.deviceSnapshot(), nil
	case <-time.After(s.config.ReadyTimeout):
		return s.deviceSnapshot(), nil
	case <-ctx.Done():
		return s.deviceSnapshot(), ctx.Err()
	}
}

// deviceSnapshot returns a copy of the device login state, taking s.mu.
func (s *DeviceService[S]) deviceSnapshot() DeviceState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.device
}

// consumeDeviceLoginOutput scans the login command's output line by line,
// strips color codes, records the verification URL and user code it finds, and
// keeps the last deviceOutputKeep bytes for the completion resolver. It
// broadcasts when either value changes and calls markReady once both are known.
// Lines from a login that a newer one replaced are ignored. It drains reader to
// the end so the command never blocks writing.
func (s *DeviceService[S]) consumeDeviceLoginOutput(generation uint64, reader io.Reader, markReady func()) {
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := ansiEscapeRE.ReplaceAllString(scanner.Text(), "")
		changed := false
		s.mu.Lock()
		if generation != s.generation {
			s.mu.Unlock()
			continue
		}
		if url := s.config.URLPattern.FindString(line); url != "" {
			changed = changed || s.device.VerificationURI != url
			s.device.VerificationURI = url
		}
		if code := s.config.CodePattern.FindString(line); code != "" {
			changed = changed || s.device.UserCode != code
			s.device.UserCode = code
			if s.device.ExpiresAt == 0 {
				s.device.ExpiresAt = time.Now().Add(s.config.LoginTTL).Unix()
			}
		}
		s.output += line + "\n"
		if len(s.output) > deviceOutputKeep {
			s.output = s.output[len(s.output)-deviceOutputKeep:]
		}
		ready := s.device.VerificationURI != "" && s.device.UserCode != ""
		if changed {
			s.broadcastLocked()
		}
		s.mu.Unlock()
		if ready {
			markReady()
		}
	}
	// A line longer than the scanner buffer stops Scan early. Keep draining
	// so the command is never blocked writing to a pipe nobody reads.
	_, _ = io.Copy(io.Discard, reader)
}

// finishDeviceLogin records the outcome of an exited login command: it marks
// the login inactive, lets ResolveCompletion decide from the exit error and
// output tail whether it completed or failed, and broadcasts. ResolveCompletion
// runs with s.mu held. A login that a newer one replaced is ignored.
func (s *DeviceService[S]) finishDeviceLogin(generation uint64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		// A newer login replaced this process; its state is not ours.
		return
	}

	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}

	state := s.device
	state.Active = false
	completion := s.config.ResolveCompletion(err, OutputTail(s.output, completionOutputLimit))
	state.Completed = completion.Completed
	state.Error = completion.Error
	s.device = state
	s.broadcastLocked()
}

// Broadcast pushes the current status to every subscriber.
func (s *DeviceService[S]) Broadcast() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broadcastLocked()
}

// statusLocked builds the provider status from the current device state. The
// caller must hold s.mu.
func (s *DeviceService[S]) statusLocked() S {
	return s.config.BuildStatus()(s.device)
}

// broadcastLocked sends the current status to every subscriber, dropping and
// closing any whose buffer is full. The caller must hold s.mu.
func (s *DeviceService[S]) broadcastLocked() {
	status := s.statusLocked()
	for ch := range s.subs {
		select {
		case ch <- status:
		default:
			delete(s.subs, ch)
			close(ch)
		}
	}
}
