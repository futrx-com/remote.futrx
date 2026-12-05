import type { ChatMessageBlock } from "@/modules/chat/models/chatMessage.ts";
import { AssistantMessage } from "@/modules/chat/components/messages/AssistantMessage.tsx";
import { ErrorMessage } from "@/modules/chat/components/messages/ErrorMessage.tsx";
import { UserMessage } from "@/modules/chat/components/messages/UserMessage.tsx";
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
      streamingPresentation={streamingPresentation}
      chatId={chatId}
      cwd={cwd}
      onAnswerQuestion={onAnswerQuestion}
      onRespondInteraction={onRespondInteraction}
    />
  );
}
