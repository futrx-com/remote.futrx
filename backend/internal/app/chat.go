package app

import (
	"context"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	chattransport "github.com/futrx-com/remote.futrx.com/internal/features/chat/transport"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

// chatRuns adapts the run feature's hub and service to the chat socket's
// live runs.
type chatRuns struct {
	hub  *runservice.Hub
	runs *runservice.Service
}

// newChats builds the chat routes and the chat socket. Without the auth
// service every caller is treated as an administrator.
func newChats(deps Dependencies, recorder coreaudit.Recorder) (*chattransport.Handler, *chattransport.Socket) {
	authenticationDisabled := deps.Services.Auth == nil
	chatHandler := chattransport.New(deps.Services.Chats, deps.Services.ChatAccess, chattransport.Config{
		AuthenticationDisabled: authenticationDisabled,
		SendProjectError:       sendProjectError,
	})
	live := chatservice.NewLive(chatRuns{hub: deps.Services.Runs, runs: deps.Services.Prompt})
	chatSocket := chattransport.NewSocket(deps.Services.Chats, deps.Services.ChatAccess, live, chattransport.SocketConfig{
		AuthenticationDisabled: authenticationDisabled,
		RunContext:             chatRunContext,
	})
	return chatHandler, chatSocket
}

// chatRunContext returns the context a run started from the chat socket
// begins with: rooted in Background, since the run outlives the request that
// opened the socket, and carrying that request's audit caller with email and
// isAdmin as the actor and the session subject the auth middleware recorded.
// Without email it keeps the recorded actor.
func chatRunContext(r *http.Request, email string, isAdmin bool) context.Context {
	caller := coreaudit.RequestCaller(r)
	caller.Actor = coreaudit.Actor{Email: email, IsAdmin: isAdmin}
	if resolved, ok := coreaudit.CallerFrom(r.Context()); ok {
		caller.Actor.Sub = resolved.Actor.Sub
		if caller.Actor.Email == "" {
			caller.Actor = resolved.Actor
		}
	}
	return coreaudit.WithCaller(context.Background(), caller)
}

// Follow subscribes to the chat's events after afterSeq.
func (c chatRuns) Follow(ctx context.Context, id chat.ID, afterSeq int64) (chatservice.Feed, error) {
	subscription, err := c.hub.SubscribeAfter(ctx, id, afterSeq)
	if err != nil {
		return nil, err
	}
	return subscription, nil
}

// Start starts a run of the prompt as the input's caller.
func (c chatRuns) Start(input chatservice.PromptInput, transient func(chat.Event)) error {
	_, err := c.runs.Start(runservice.StartInput{
		ChatID:        input.ChatID,
		Prompt:        input.Prompt,
		Actor:         runservice.Actor{Email: input.Email, IsAdmin: input.IsAdmin},
		ParentContext: input.ParentContext,
		BrowserDevice: input.BrowserDevice,
	}, transient)
	return err
}

// CancelPrompt asks the chat's run to stop.
func (c chatRuns) CancelPrompt(ctx context.Context, id chat.ID) bool {
	return c.runs.CancelPrompt(ctx, id)
}

// RespondInteraction hands an answer to the chat's run.
func (c chatRuns) RespondInteraction(id chat.ID, response harnessservice.InteractionResponse) error {
	return c.runs.RespondInteraction(id, response)
}
