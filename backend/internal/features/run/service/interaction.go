package service

import (
	"strings"
	"sync"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// interactionResponseRouter hands the browser's answers to the agent's
// questions to the chat's active run.
type interactionResponseRouter struct {
	mu     sync.Mutex
	routes map[chatservice.ID]interactionResponseRoute
}

// interactionResponseRoute is the active run of a chat and its answer queue.
type interactionResponseRoute struct {
	runID     uint64
	responses chan harness.InteractionResponse
}

// newInteractionResponseRouter returns a router with no active runs.
func newInteractionResponseRouter() interactionResponseRouter {
	return interactionResponseRouter{
		routes: make(map[chatservice.ID]interactionResponseRoute),
	}
}

// open routes the chat's answers to the run's new queue, which it returns.
func (router *interactionResponseRouter) open(
	chatID chatservice.ID,
	runID uint64,
) chan harness.InteractionResponse {
	responses := make(
		chan harness.InteractionResponse,
		configconstants.PromptInteractionResponseQueueCapacity,
	)
	router.mu.Lock()
	if router.routes == nil {
		router.routes = make(map[chatservice.ID]interactionResponseRoute)
	}
	router.routes[chatID] = interactionResponseRoute{runID: runID, responses: responses}
	router.mu.Unlock()
	return responses
}

// respond queues an answer for the chat's active run without waiting.
func (router *interactionResponseRouter) respond(
	chatID chatservice.ID,
	response harness.InteractionResponse,
) error {
	if strings.TrimSpace(response.ID) == "" || (len(response.Result) == 0 && len(response.Error) == 0) {
		return run.ErrNoPendingInteraction
	}
	router.mu.Lock()
	route, ok := router.routes[chatID]
	router.mu.Unlock()
	if !ok {
		return run.ErrNoPendingInteraction
	}
	select {
	case route.responses <- response:
		return nil
	default:
		return run.ErrInteractionQueueFull
	}
}

// remove stops routing to the run, unless a newer run owns the chat.
func (router *interactionResponseRouter) remove(chatID chatservice.ID, runID uint64) {
	router.mu.Lock()
	if route, ok := router.routes[chatID]; ok && route.runID == runID {
		delete(router.routes, chatID)
	}
	router.mu.Unlock()
}
