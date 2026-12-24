package rpc

import (
	"errors"
	"net"
	"net/rpc"
	"testing"

	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

type agentTurnsStub struct {
	panicStart bool
	forgot     string
}

func (s *agentTurnsStub) Start(api.AgentTurnRequest) (api.AgentTurn, error) {
	if s.panicStart {
		panic("provider panic")
	}
	return api.AgentTurn{Status: "running"}, nil
}
func (s *agentTurnsStub) Read(q api.AgentTurnQuery) (api.AgentTurn, error) {
	if q.ProfileOnly {
		zero := 0.0
		return api.AgentTurn{Profile: &api.AgentTurnProfile{TurnID: "id", Performance: api.AgentPerformance{OutputTokensPerSecond: &zero}, Usage: &api.AgentTurnUsage{CreditsUsed: &zero}}}, nil
	}
	return api.AgentTurn{}, api.ErrAgentTurnNotFound
}
func (s *agentTurnsStub) Forget(id string) error { s.forgot = id; return api.ErrAgentBusy }
func TestAgentCallbackPreservesErrorsAndRecoversPanics(t *testing.T) {
	stub := &agentTurnsStub{}
	server := rpc.NewServer()
	if err := server.RegisterName("Plugin", &agentTurnsServer{impl: stub}); err != nil {
		t.Fatal(err)
	}
	host, child := net.Pipe()
	defer host.Close()
	go server.ServeConn(host)
	transport := rpc.NewClient(child)
	defer transport.Close()
	client := &agentTurnsClient{client: transport}
	if turn, err := client.Start(api.AgentTurnRequest{}); err != nil || turn.Status != "running" {
		t.Fatalf("start: %+v %v", turn, err)
	}
	if _, err := client.Read(api.AgentTurnQuery{}); !errors.Is(err, api.ErrAgentTurnNotFound) {
		t.Fatalf("typed error: %v", err)
	}
	turn, err := client.Read(api.AgentTurnQuery{ProfileOnly: true})
	if err != nil || turn.Profile == nil || turn.Profile.TurnID != "id" || turn.Profile.Usage == nil || turn.Profile.Usage.CreditsUsed == nil || *turn.Profile.Usage.CreditsUsed != 0 || turn.Profile.Usage.CostUSD != nil || turn.Profile.Performance.OutputTokensPerSecond == nil {
		t.Fatalf("profile lost a reported zero: %+v %v", turn.Profile, err)
	}
	if err := client.Forget("job"); !errors.Is(err, api.ErrAgentBusy) || stub.forgot != "job" {
		t.Fatalf("forget: %v", err)
	}
	stub.panicStart = true
	if _, err := client.Start(api.AgentTurnRequest{}); err == nil {
		t.Fatal("panic disappeared across callback")
	}
}
