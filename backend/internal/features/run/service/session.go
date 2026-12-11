package service

import (
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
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
	meta.SetSessionID(servicechat.Provider(provider), "")
}

// providerIDFromChatProvider is the harness that runs a chat's provider.
func providerIDFromChatProvider(provider servicechat.Provider) harnessservice.ProviderID {
	return servicechat.NormalizeProvider(provider)
}

// sessionIDForProvider is the chat's native session with provider.
func sessionIDForProvider(meta ChatMeta, provider harnessservice.ProviderID) string {
	return meta.SessionID(servicechat.Provider(provider))
}
