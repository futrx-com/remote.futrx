import { useEffect, useRef } from "preact/hooks";
import { extensionEventService } from "@/core/state/memory/web/extensionEvents.web.ts";
import { EXTENSION_EVENTS } from "@/modules/applications/constants/web/extensions.web.ts";
import type { ChatStatus } from "@/modules/chat/models/chat.ts";
import {
  chatRunFinished,
  type ChatRunSnapshot,
} from "@/modules/chat/services/web/chatRunTransition.web.ts";

// Announces `chat.run.finished` to applications when the open chat's agent run
// stops streaming, so an extension can re-check the workspace the run may have
// changed without polling.
export function useChatRunFinishedEvent({
  chatId,
  projectId,
  cwd,
  status,
}: {
  chatId: string;
  projectId?: string;
  cwd?: string;
  status: ChatStatus;
}) {
  const previousRef = useRef<ChatRunSnapshot | null>(null);

  useEffect(() => {
    const next = { chatId, status };
    const finished = chatRunFinished(previousRef.current, next);
    previousRef.current = next;
    if (!finished) return;
    extensionEventService.emit(EXTENSION_EVENTS.chatRunFinished, {
      chatId,
      ...(projectId ? { projectId } : {}),
      ...(cwd ? { cwd } : {}),
    });
  }, [chatId, projectId, cwd, status]);
}
