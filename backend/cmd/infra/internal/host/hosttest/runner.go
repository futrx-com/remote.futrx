// Package hosttest provides a scripted host.Runner for tests.
package hosttest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Runner is a scripted host.Runner. Each expectation matches a command line by
// prefix; the most recently added match wins, so a test can override a default
// response. Commands without an expectation fail the test.
type Runner struct {
	t     testing.TB
	mu    sync.Mutex
	rules []*Rule
	calls []host.Command
	paths map[string]bool
}

// Rule is one scripted response.
type Rule struct {
	prefix  string
	stdout  string
	err     error
	handler func(host.Command) (string, error)
	times   int
	limit   int
}

// New returns a Runner that fails t on unexpected commands.
func New(t testing.TB) *Runner {
	return &Runner{t: t, paths: map[string]bool{}}
}

// On adds an expectation for command lines starting with prefix and returns
// the rule so the response can be configured. An empty response succeeds with
// no output.
func (r *Runner) On(prefix string) *Rule {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule := &Rule{prefix: prefix}
	r.rules = append(r.rules, rule)
	return rule
}

// Have marks executables that LookPath finds.
func (r *Runner) Have(names ...string) *Runner {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, name := range names {
		r.paths[name] = true
	}
	return r
}

// Run records c and returns the scripted error. Scripted output is discarded,
// as a streamed command's output goes to the console. A Fail rule's standard
// error is written to c.Stderr when the command asks for it; a Do handler
// writes its own.
func (r *Runner) Run(_ context.Context, c host.Command) error {
	_, err := r.respond(c)
	return err
}

// Output records c and returns the scripted output and error.
func (r *Runner) Output(_ context.Context, c host.Command) (string, error) {
	return r.respond(c)
}

// LookPath finds executables marked with Have.
func (r *Runner) LookPath(name string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.paths[name] {
		return "/usr/bin/" + name, nil
	}
	return "", exec.ErrNotFound
}

// Calls returns every command line run so far, in order.
func (r *Runner) Calls() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	lines := make([]string, len(r.calls))
	for i, call := range r.calls {
		lines[i] = call.String()
	}
	return lines
}

// Commands returns every command run so far, in order.
func (r *Runner) Commands() []host.Command {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]host.Command(nil), r.calls...)
}

// Ran reports whether a command line starting with prefix ran.
func (r *Runner) Ran(prefix string) bool {
	for _, line := range r.Calls() {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// respond records c and finds its rule.
func (r *Runner) respond(c host.Command) (string, error) {
	r.mu.Lock()
	r.calls = append(r.calls, c)
	line := c.String()
	var match *Rule
	for i := len(r.rules) - 1; i >= 0; i-- {
		rule := r.rules[i]
		if strings.HasPrefix(line, rule.prefix) && (rule.limit == 0 || rule.times < rule.limit) {
			match = rule
			break
		}
	}
	if match != nil {
		match.times++
	}
	r.mu.Unlock()
	if match == nil {
		r.t.Errorf("unexpected command: %s", line)
		return "", fmt.Errorf("unexpected command: %s", line)
	}
	if match.handler != nil {
		return match.handler(c)
	}
	if c.Stdin != nil {
		_, _ = io.Copy(io.Discard, c.Stdin)
	}
	var exit *host.ExitError
	if c.Stderr != nil && errors.As(match.err, &exit) {
		_, _ = io.WriteString(c.Stderr, exit.Stderr)
	}
	return match.stdout, match.err
}

// Return sets the rule's output.
func (rule *Rule) Return(stdout string) *Rule {
	rule.stdout = stdout
	return rule
}

// Fail makes the rule exit with code and stderr.
func (rule *Rule) Fail(code int, stderr string) *Rule {
	rule.err = &host.ExitError{Command: rule.prefix, Code: code, Stderr: stderr}
	return rule
}

// Do computes the response from the command.
func (rule *Rule) Do(handler func(host.Command) (string, error)) *Rule {
	rule.handler = handler
	return rule
}

// Once limits the rule to a single match, after which earlier rules apply.
func (rule *Rule) Once() *Rule {
	rule.limit = 1
	return rule
}

// Times reports how often the rule matched.
func (rule *Rule) Times() int {
	return rule.times
}
