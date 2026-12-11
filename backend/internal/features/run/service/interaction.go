package service

import (
	"strings"
	"sync"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// interactionResponseRouter hands the browser's answers to the agent's
// questions to the chat's active run.
type interactionResponseRouter struct {
	mu     sync.Mutex
	routes map[servicechat.ID]interactionResponseRoute
}

// interactionResponseRoute is the active run of a chat and its answer queue.
type interactionResponseRoute struct {
	runID     uint64
	responses chan harnessservice.InteractionResponse
}

// newInteractionResponseRouter returns a router with no active runs.
func newInteractionResponseRouter() interactionResponseRouter {
	return interactionResponseRouter{
		routes: make(map[servicechat.ID]interactionResponseRoute),
	}
}

// open routes the chat's answers to the run's new queue, which it returns.
func (router *interactionResponseRouter) open(
	chatID servicechat.ID,
	runID uint64,
) chan harnessservice.InteractionResponse {
	responses := make(
		chan harnessservice.InteractionResponse,
		configconstants.PromptInteractionResponseQueueCapacity,
	)
	router.mu.Lock()
	if router.routes == nil {
		router.routes = make(map[servicechat.ID]interactionResponseRoute)
	}
	router.routes[chatID] = interactionResponseRoute{runID: runID, responses: responses}
	router.mu.Unlock()
	return responses
}

// respond queues an answer for the chat's active run without waiting.
func (router *interactionResponseRouter) respond(
	chatID servicechat.ID,
	response harnessservice.InteractionResponse,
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
func (router *interactionResponseRouter) remove(chatID servicechat.ID, runID uint64) {
	router.mu.Lock()
	if route, ok := router.routes[chatID]; ok && route.runID == runID {
		delete(router.routes, chatID)
	}
	router.mu.Unlock()
}
