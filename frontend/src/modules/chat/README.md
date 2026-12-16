# chat

Everything inside a chat: the composer, transcript, tool calls, approvals, find-in-chat, and the files, history, browser, and application drawers. Follows a running chat over its WebSocket.

## State

[`useChat`](hooks/useChat.ts) owns the active transcript lifecycle on web and mobile. Platform transports load persisted events over HTTP and follow live events through [`chatStream.ts`](transport/socket/web/chatStream.web.ts). [`composerSessionStore.ts`](state/persistent/web/composerSessionStore.web.ts) keeps drafts and queued prompts per chat for the current browser tab.

## Interfaces

The chat page renders [`ChatContainer`](ui/web/ChatContainer.web.tsx). [`useChatFind`](hooks/web/useChatFind.web.ts) drives in-chat search and [`chatTranscriptApi.ts`](transport/http/web/chatTranscriptApi.web.ts) serves transcript and search requests.

[User documentation](../../../../docs/02-user-guide/03-chat-and-agent-controls.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
