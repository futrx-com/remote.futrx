# chat

Everything inside a chat: the composer, transcript, tool calls, approvals, find-in-chat, and the files, history, browser, and application drawers. Follows a running chat over its WebSocket.

## State

[`useChat`](hooks/useChat.ts) owns the active transcript lifecycle. It loads persisted events over HTTP and follows live events through [`chatStream.ts`](transport/socket/chatStream.ts). [`composerSessionStore.ts`](state/persistent/composerSessionStore.ts) keeps drafts and queued prompts per chat for the current browser tab.

## Interfaces

The chat page renders [`ChatContainer`](ui/web/ChatContainer.tsx). [`useChatFind`](hooks/useChatFind.ts) drives in-chat search and [`chatTranscriptApi.ts`](transport/http/chatTranscriptApi.ts) serves transcript and search requests.

[User documentation](../../../../docs/02-user-guide/03-chat-and-agent-controls.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
