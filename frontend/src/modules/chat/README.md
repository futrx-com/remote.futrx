# chat

Everything inside a chat: the composer, transcript, tool calls, approvals, find-in-chat, and the files, history, browser, and application drawers. Follows a running chat over its WebSocket.

## State

[`useChat`](hooks/useChat.ts) owns the active transcript lifecycle on web and mobile. Platform transports load persisted events over HTTP and follow live events through [`chatStream.ts`](transport/chatStream.web.ts). [`composerSessionStore.ts`](state/composerSessionStore.web.ts) keeps drafts and queued prompts per chat for the current browser tab.

## Interfaces

The chat page renders [`ChatContainer`](ui/web/ChatContainer.tsx). [`useChatFind`](hooks/useChatFind.web.ts) drives in-chat search and [`chatTranscriptApi.ts`](transport/chatTranscriptApi.web.ts) serves transcript and search requests.

On mobile, [`ChatComposer.mobile.tsx`](../../core/layouts/chat/ChatComposer.mobile.tsx) assembles the components in [`ui/mobile/composer/`](ui/mobile/composer/): the model, skill and execution pickers, the `/skill` palette, attachments, queued prompts and send controls. They read the mobile workspace state, and [`useSkillCommands`](hooks/useSkillCommands.ts) keeps skill services out of the UI. See [Shared UI across web and mobile](../../../../docs/dev/02-shared-ui-and-mobile.md).

[User documentation](../../../../docs/02-user-guide/02-chats.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
