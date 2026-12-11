package tests

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type blockedStartGate bool

func (g blockedStartGate) Blocked() bool { return bool(g) }

func TestStartRejectsPromptDuringWorkspaceMaintenance(t *testing.T) {
	svc := service.New(nil, nil, nil, nil, service.WithStartGate(blockedStartGate(true)))
	var transient servicechat.Event
	_, err := svc.Start(service.StartInput{ChatID: "aabbcc11", Prompt: "hello"}, func(event servicechat.Event) {
		transient = event
	})
	if !errors.Is(err, run.ErrMaintenance) {
		t.Fatalf("Start error = %v, want run.ErrMaintenance", err)
	}
	if transient.Type != "error" || transient.Message != run.ErrMaintenance.Error() {
		t.Fatalf("transient event = %+v", transient)
	}
}
