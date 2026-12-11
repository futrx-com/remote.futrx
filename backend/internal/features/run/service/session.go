package service

import (
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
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
	meta.SetSessionID(servicechat.Provider(provider), "")
}

// providerIDFromChatProvider is the harness that runs a chat's provider.
func providerIDFromChatProvider(provider servicechat.Provider) harness.ProviderID {
	return servicechat.NormalizeProvider(provider)
}

// sessionIDForProvider is the chat's native session with provider.
func sessionIDForProvider(meta ChatMeta, provider harness.ProviderID) string {
	return meta.SessionID(servicechat.Provider(provider))
}
