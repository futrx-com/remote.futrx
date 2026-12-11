package service

import (
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// withTurnID stamps every event of a run with its turn.
func withTurnID(turnID string, emit func(ChatEvent)) func(ChatEvent) {
	return func(event ChatEvent) {
		event.TurnID = turnID
		emit(event)
	}
}

// clearSessionIDForProvider forgets the chat's native session with provider.
func clearSessionIDForProvider(meta *ChatMeta, provider harness.ProviderID) {
	meta.SetSessionID(chatservice.Provider(provider), "")
}

// providerIDFromChatProvider is the harness that runs a chat's provider.
func providerIDFromChatProvider(provider chatservice.Provider) harness.ProviderID {
	return chatservice.NormalizeProvider(provider)
}

// sessionIDForProvider is the chat's native session with provider.
func sessionIDForProvider(meta ChatMeta, provider harness.ProviderID) string {
	return meta.SessionID(chatservice.Provider(provider))
}
