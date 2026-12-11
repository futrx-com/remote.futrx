package tests

import (
	"errors"
	"testing"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

type blockedStartGate bool

func (g blockedStartGate) Blocked() bool { return bool(g) }

func TestStartRejectsPromptDuringWorkspaceMaintenance(t *testing.T) {
	svc := service.New(nil, nil, nil, nil, service.WithStartGate(blockedStartGate(true)))
	var transient chatservice.Event
	_, err := svc.Start(service.StartInput{ChatID: "aabbcc11", Prompt: "hello"}, func(event chatservice.Event) {
		transient = event
	})
	if !errors.Is(err, run.ErrMaintenance) {
		t.Fatalf("Start error = %v, want run.ErrMaintenance", err)
	}
	if transient.Type != "error" || transient.Message != run.ErrMaintenance.Error() {
		t.Fatalf("transient event = %+v", transient)
	}
}
