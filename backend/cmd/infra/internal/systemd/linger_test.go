package systemd

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

func TestEnableRootLingerIsIdempotent(t *testing.T) {
	runner := hosttest.New(t).Have("loginctl")
	runner.On("loginctl enable-linger root")
	var out bytes.Buffer
	console := host.Console{Out: &out, Err: &out}
	EnableRootLinger(context.Background(), runner, console)
	EnableRootLinger(context.Background(), runner, console)
	calls := runner.Calls()
	if len(calls) != 2 || calls[0] != "loginctl enable-linger root" || calls[1] != calls[0] {
		t.Errorf("calls = %v", calls)
	}
	if out.Len() != 0 {
		t.Errorf("successful enable warned: %q", out.String())
	}
}

func TestEnableRootLingerWarnsWithoutFailing(t *testing.T) {
	runner := hosttest.New(t).Have("loginctl")
	runner.On("loginctl enable-linger root").Fail(1, "")
	var out bytes.Buffer
	EnableRootLinger(context.Background(), runner, host.Console{Out: &out, Err: &out})
	if !strings.Contains(out.String(), "Could not enable root linger") {
		t.Errorf("failure was silent: %q", out.String())
	}

	missing := hosttest.New(t)
	out.Reset()
	EnableRootLinger(context.Background(), missing, host.Console{Out: &out, Err: &out})
	if !strings.Contains(out.String(), "loginctl is unavailable") {
		t.Errorf("missing loginctl was silent: %q", out.String())
	}
	if len(missing.Calls()) != 0 {
		t.Errorf("ran %v without loginctl", missing.Calls())
	}
}
