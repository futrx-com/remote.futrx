package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/rpc"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

type BindAgentTurnsArgs struct{ BrokerID uint32 }
type BindAgentTurnsReply struct{ Error string }
type AgentStartArgs struct{ Request applications.AgentTurnRequest }
type AgentReadArgs struct{ Query applications.AgentTurnQuery }
type AgentForgetArgs struct{ RequestID string }
type AgentTurnReply struct {
	Turn        applications.AgentTurn
	Error, Code string
}

type runtimeAgentTurns struct {
	mu   sync.RWMutex
	impl applications.AgentTurns
}

func (r *runtimeAgentTurns) capability() (applications.AgentTurns, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.impl == nil {
		return nil, applications.ErrAgentUnavailable
	}
	return r.impl, nil
}
func (r *runtimeAgentTurns) Start(in applications.AgentTurnRequest) (applications.AgentTurn, error) {
	i, err := r.capability()
	if err != nil {
		return applications.AgentTurn{}, err
	}
	return i.Start(in)
}
func (r *runtimeAgentTurns) Read(in applications.AgentTurnQuery) (applications.AgentTurn, error) {
	i, err := r.capability()
	if err != nil {
		return applications.AgentTurn{}, err
	}
	return i.Read(in)
}
func (r *runtimeAgentTurns) Forget(id string) error {
	i, err := r.capability()
	if err != nil {
		return err
	}
	return i.Forget(id)
}
func (c *Client) BindAgentTurns(turns applications.AgentTurns) error {
	if turns == nil || c.broker == nil {
		return applications.ErrAgentUnavailable
	}
	id := c.broker.NextId()
	broker, _ := c.broker.(streamBroker)
	go c.broker.AcceptAndServe(id, &agentTurnsServer{impl: turns, broker: broker})
	var reply BindAgentTurnsReply
	if err := c.client.Call("Plugin.BindAgentTurns", BindAgentTurnsArgs{BrokerID: id}, &reply); err != nil {
		return err
	}
	if reply.Error != "" {
		return errors.New(reply.Error)
	}
	return nil
}
func (s *server) BindAgentTurns(args BindAgentTurnsArgs, reply *BindAgentTurnsReply) error {
	if s.turns == nil || s.broker == nil {
		reply.Error = "backend did not request application agent runtime"
		return nil
	}
	conn, err := s.broker.Dial(args.BrokerID)
	if err != nil {
		reply.Error = err.Error()
		return nil
	}
	s.turns.mu.Lock()
	defer s.turns.mu.Unlock()
	if s.turns.impl != nil {
		_ = conn.Close()
		reply.Error = "agent runtime already bound"
		return nil
	}
	s.turns.impl = &agentTurnsClient{client: rpc.NewClient(conn), broker: s.broker}
	return nil
}

type agentTurnsServer struct {
	impl   applications.AgentTurns
	broker streamBroker
}

func (s *agentTurnsServer) Start(args AgentStartArgs, reply *AgentTurnReply) error {
	turn, err := recovered(func() (applications.AgentTurn, error) { return s.impl.Start(args.Request) })
	reply.Turn = turn
	setAgentError(reply, err)
	return nil
}
func (s *agentTurnsServer) Read(args AgentReadArgs, reply *AgentTurnReply) error {
	turn, err := recovered(func() (applications.AgentTurn, error) { return s.impl.Read(args.Query) })
	reply.Turn = turn
	setAgentError(reply, err)
	return nil
}
func (s *agentTurnsServer) Forget(args AgentForgetArgs, reply *AgentTurnReply) error {
	_, err := recovered(func() (struct{}, error) { return struct{}{}, s.impl.Forget(args.RequestID) })
	setAgentError(reply, err)
	return nil
}

var agentErrors = map[string]error{
	"access": applications.ErrAgentAccess, "busy": applications.ErrAgentBusy,
	"not-found": applications.ErrAgentTurnNotFound, "changed": applications.ErrAgentRequestChanged,
	"unavailable": applications.ErrAgentUnavailable,
}

func setAgentError(reply *AgentTurnReply, err error) {
	if err == nil {
		return
	}
	reply.Error = err.Error()
	for code, target := range agentErrors {
		if errors.Is(err, target) {
			reply.Code = code
			break
		}
	}
}

type agentTurnsClient struct {
	client *rpc.Client
	broker streamBroker
}

func (c *agentTurnsClient) call(method string, args any) (applications.AgentTurn, error) {
	var reply AgentTurnReply
	if err := c.client.Call("Plugin."+method, args, &reply); err != nil {
		return applications.AgentTurn{}, err
	}
	if reply.Error != "" {
		if target := agentErrors[reply.Code]; target != nil {
			return applications.AgentTurn{}, fmt.Errorf("%w: %s", target, reply.Error)
		}
		return applications.AgentTurn{}, errors.New(reply.Error)
	}
	return reply.Turn, nil
}
func (c *agentTurnsClient) Start(in applications.AgentTurnRequest) (applications.AgentTurn, error) {
	// Legacy hosts ignore unknown gob fields. A separate method prevents
	// them from executing a restricted request with full CLI permissions.
	if in.Overrides != nil {
		return c.call("StartCustom", AgentStartArgs{in})
	}
	return c.call("Start", AgentStartArgs{in})
}
func (c *agentTurnsClient) Read(in applications.AgentTurnQuery) (applications.AgentTurn, error) {
	return c.call("Read", AgentReadArgs{in})
}
func (c *agentTurnsClient) Forget(id string) error {
	_, err := c.call("Forget", AgentForgetArgs{id})
	return err
}

type AgentCatalogArgs struct{ ChatID, OwnerEmail string }
type AgentCatalogReply struct {
	Harnesses []applications.AgentHarness
	Result    AgentTurnReply
}

func (r *runtimeAgentTurns) Catalog(id, email string) ([]applications.AgentHarness, error) {
	impl, err := r.capability()
	if err != nil {
		return nil, err
	}
	c, ok := impl.(applications.AgentCatalog)
	if !ok {
		return nil, applications.ErrAgentUnavailable
	}
	return c.Catalog(id, email)
}
func (s *agentTurnsServer) Catalog(args AgentCatalogArgs, reply *AgentCatalogReply) error {
	items, err := recovered(func() ([]applications.AgentHarness, error) {
		c, ok := s.impl.(applications.AgentCatalog)
		if !ok {
			return nil, applications.ErrAgentUnavailable
		}
		return c.Catalog(args.ChatID, args.OwnerEmail)
	})
	reply.Harnesses = items
	setAgentError(&reply.Result, err)
	return nil
}
func (c *agentTurnsClient) Catalog(id, email string) ([]applications.AgentHarness, error) {
	var reply AgentCatalogReply
	if err := c.client.Call("Plugin.Catalog", AgentCatalogArgs{id, email}, &reply); err != nil {
		return nil, err
	}
	if err := agentErrors[reply.Result.Code]; err != nil {
		return nil, err
	}
	if reply.Result.Error != "" {
		return nil, errors.New(reply.Result.Error)
	}
	return reply.Harnesses, nil
}

func (s *agentTurnsServer) StartCustom(args AgentStartArgs, reply *AgentTurnReply) error {
	if args.Request.Overrides == nil {
		return applications.ErrAgentAccess
	}
	return s.Start(args, reply)
}

// streamBroker supplies a separate, full-duplex connection per turn.
type streamBroker interface {
	NextId() uint32
	Accept(uint32) (net.Conn, error)
	Dial(uint32) (net.Conn, error)
}

type streamFrame struct {
	Event *applications.AgentStreamEvent `json:"event,omitempty"`
	Final *AgentTurnReply                `json:"final,omitempty"`
}

func (r *runtimeAgentTurns) Stream(ctx context.Context, in applications.AgentTurnRequest, handler applications.AgentStreamHandler) (applications.AgentTurn, error) {
	impl, err := r.capability()
	if err != nil {
		return applications.AgentTurn{}, err
	}
	streamer, ok := impl.(applications.AgentStreamer)
	if !ok {
		return applications.AgentTurn{}, applications.ErrAgentUnavailable
	}
	return streamer.Stream(ctx, in, handler)
}

// OpenStream allocates the channel on this installation's own broker. The
// host only starts work after the calling backend connects.
func (s *agentTurnsServer) OpenStream(args AgentStartArgs, reply *uint32) error {
	streamer, ok := s.impl.(applications.AgentStreamer)
	if !ok || s.broker == nil {
		return applications.ErrAgentUnavailable
	}
	id := s.broker.NextId()
	*reply = id
	go func() {
		conn, err := s.broker.Accept(id)
		if err == nil {
			serveAgentStream(conn, streamer, args.Request)
		}
	}()
	return nil
}

// serveAgentStream watches the connection for cancellation even while the
// provider is silent. Only a tool's text result can travel toward the host.
func serveAgentStream(conn net.Conn, streamer applications.AgentStreamer, in applications.AgentTurnRequest) {
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	results := make(chan applications.AgentToolResult)
	go func() {
		defer cancel()
		decoder := json.NewDecoder(conn)
		for {
			var result applications.AgentToolResult
			if err := decoder.Decode(&result); err != nil {
				return
			}
			select {
			case results <- result:
			case <-ctx.Done():
				return
			}
		}
	}()
	encoder := json.NewEncoder(conn)
	turn, err := recovered(func() (applications.AgentTurn, error) {
		return streamer.Stream(ctx, in, func(e applications.AgentStreamEvent) (applications.AgentToolResult, error) {
			var zero applications.AgentToolResult
			if err := encoder.Encode(streamFrame{Event: &e}); err != nil {
				return zero, err
			}
			if e.Type != "tool_call" {
				return zero, nil
			}
			select {
			case r := <-results:
				return r, nil
			case <-ctx.Done():
				return zero, ctx.Err()
			}
		})
	})
	reply := AgentTurnReply{Turn: turn}
	setAgentError(&reply, err)
	_ = encoder.Encode(streamFrame{Final: &reply})
}

func (c *agentTurnsClient) Stream(ctx context.Context, in applications.AgentTurnRequest, handler applications.AgentStreamHandler) (applications.AgentTurn, error) {
	var zero applications.AgentTurn
	if c.broker == nil || handler == nil {
		return zero, applications.ErrAgentUnavailable
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	var id uint32
	if err := c.client.Call("Plugin.OpenStream", AgentStartArgs{in}, &id); err != nil {
		return zero, err
	}
	conn, err := c.broker.Dial(id)
	if err != nil {
		return zero, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	decoder, encoder := json.NewDecoder(conn), json.NewEncoder(conn)
	for {
		var frame streamFrame
		if err := decoder.Decode(&frame); err != nil {
			if ctx.Err() != nil {
				return zero, ctx.Err()
			}
			return zero, err
		}
		if f := frame.Final; f != nil {
			if e := agentErrors[f.Code]; e != nil {
				return f.Turn, e
			}
			if f.Error != "" {
				return f.Turn, errors.New(f.Error)
			}
			return f.Turn, nil
		}
		if frame.Event == nil {
			return zero, applications.ErrAgentUnavailable
		}
		result, err := handler(*frame.Event)
		if err != nil {
			return zero, err
		}
		if frame.Event.Type == "tool_call" {
			if err := encoder.Encode(result); err != nil {
				return zero, err
			}
		}
	}
}
