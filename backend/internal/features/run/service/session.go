package service

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// withTurnID stamps every event of a run with its turn.
func withTurnID(turnID string, emit func(ChatEvent)) func(ChatEvent) {
	return func(event ChatEvent) {
		event.TurnID = turnID
		emit(event)
	}
}

// clearSessionIDForProvider forgets the chat's native session with provider.
func clearSessionIDForProvider(meta *ChatMeta, provider harnessservice.ProviderID) {
	meta.SetSessionID(chat.Provider(provider), "")
}

// providerIDFromChatProvider is the harness that runs a chat's provider.
func providerIDFromChatProvider(provider chat.Provider) harnessservice.ProviderID {
	return chat.NormalizeProvider(provider)
}

// sessionIDForProvider is the chat's native session with provider.
func sessionIDForProvider(meta ChatMeta, provider harnessservice.ProviderID) string {
	return meta.SessionID(chat.Provider(provider))
}
