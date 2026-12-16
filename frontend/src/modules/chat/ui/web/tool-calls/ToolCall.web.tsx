import { useToolCall } from "@/modules/chat/hooks/web/useToolCall.web.ts";
import { AskUserQuestion } from "@/modules/chat/ui/web/tool-calls/ask-user-question/AskUserQuestion.web.tsx";
import type {
  AskInput,
  ToolCallProps,
} from "@/modules/chat/models/web/toolCalls.web.ts";
import { useTranscriptContent } from "@/modules/chat/hooks/web/useTranscriptContent.web.ts";
import { BashCall } from "@/modules/chat/ui/web/tool-calls/renderers/BashCall.web.tsx";
import { EditCall } from "@/modules/chat/ui/web/tool-calls/renderers/EditCall.web.tsx";
import { GenericCall } from "@/modules/chat/ui/web/tool-calls/renderers/GenericCall.web.tsx";
import { PatchCall } from "@/modules/chat/ui/web/tool-calls/renderers/PatchCall.web.tsx";
import { ReadCall } from "@/modules/chat/ui/web/tool-calls/renderers/ReadCall.web.tsx";
import { SearchCall } from "@/modules/chat/ui/web/tool-calls/renderers/SearchCall.web.tsx";
import { WriteCall } from "@/modules/chat/ui/web/tool-calls/renderers/WriteCall.web.tsx";

export function ToolCall(props: ToolCallProps) {
  const { toolOutputPreviewLimit } = useToolCall();

  const {
    toolUseId,
    chatId,
    name,
    input,
    output,
    outputRef,
    outputBytes,
    onAnswerQuestion,
  } = props;
  const response = useTranscriptContent({
    chatId,
    content: output,
    contentRef: outputRef,
    contentBytes: outputBytes,
    inlinePreviewLimit: toolOutputPreviewLimit(name),
  });

  if (name === "AskUserQuestion" && toolUseId && chatId && onAnswerQuestion) {
    return (
      <AskUserQuestion
        toolUseId={toolUseId}
        chatId={chatId}
        input={(input as unknown as AskInput) ?? { questions: [] }}
        onSubmit={onAnswerQuestion}
      />
    );
  }

  const rendererProps = {
    ...props,
    output: response.content,
    outputExpanded: response.expanded,
    onOpen:
      response.canExpand && (!outputRef || !!chatId)
        ? () => {
            if (!response.disabled) void response.load();
          }
        : undefined,
    loadingResponse: response.loading,
  };
  let rendered;
  switch (name) {
    case "Read":
      rendered = <ReadCall {...rendererProps} />;
      break;
    case "Edit":
    case "MultiEdit":
      rendered = <EditCall {...rendererProps} />;
      break;
    case "Patch":
      rendered = <PatchCall {...rendererProps} />;
      break;
    case "Write":
      rendered = <WriteCall {...rendererProps} />;
      break;
    case "Bash":
      rendered = <BashCall {...rendererProps} />;
      break;
    case "Glob":
    case "Grep":
      rendered = <SearchCall {...rendererProps} />;
      break;
    default:
      rendered = <GenericCall {...rendererProps} />;
  }

  return (
    <>
      {rendered}
      {response.error && (
        <div class="-mt-1 mb-2 px-2 text-[11px] text-accent-red">
          {response.error}
        </div>
      )}
    </>
  );
}
