import type { ChatMessageBlock } from "@/modules/chat/models/chatMessage.ts";
import { AssistantMessage } from "@/modules/chat/ui/web/messages/AssistantMessage.web.tsx";
import { ErrorMessage } from "@/modules/chat/ui/web/messages/ErrorMessage.web.tsx";
import { UserMessage } from "@/modules/chat/ui/web/messages/UserMessage.web.tsx";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";

export function MessageBlock({
  block,
  hydratedPartIndex,
  streaming,
  chatId,
  cwd,
  onAnswerQuestion,
  onRespondInteraction,
  onRewind,
  streamingPresentation,
  startedAt,
  expandWork,
  onToggleWork,
}: {
  block: ChatMessageBlock;
  hydratedPartIndex?: number;
  streaming: boolean;
  chatId?: string;
  cwd?: string;
  onAnswerQuestion?: (text: string) => boolean;
  onRespondInteraction?: ChatInteractionResponder;
  onRewind?: (t: number, text: string) => void;
  streamingPresentation: "blocks" | "tokens";
  startedAt?: number;
  expandWork?: boolean;
  onToggleWork?: () => void;
}) {
  if (block.type === "user") {
    return (
      <UserMessage
        text={block.text}
        t={block.t}
        userEmail={block.userEmail}
        chatId={chatId}
        cwd={cwd}
        onRewind={onRewind}
      />
    );
  }

  if (block.type === "error") {
    return <ErrorMessage message={block.message} t={block.t} />;
  }

  return (
    <AssistantMessage
      block={block}
      hydratedPartIndex={hydratedPartIndex}
      streaming={streaming}
      startedAt={startedAt}
      expandWork={expandWork}
      onToggleWork={onToggleWork}
      streamingPresentation={streamingPresentation}
      chatId={chatId}
      cwd={cwd}
      onAnswerQuestion={onAnswerQuestion}
      onRespondInteraction={onRespondInteraction}
    />
  );
}
