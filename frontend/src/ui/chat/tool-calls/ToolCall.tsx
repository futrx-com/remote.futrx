import { AskUserQuestion } from "@/ui/chat/tool-calls/ask-user-question/AskUserQuestion.tsx";
import type { AskInput, ToolCallProps } from "@/ui/chat/tool-calls/ToolCallTypes.ts";
import { useTranscriptContent } from "@/state/hooks/chat/useTranscriptContent.ts";
import { BashCall } from "@/ui/chat/tool-calls/renderers/BashCall.tsx";
import { EditCall } from "@/ui/chat/tool-calls/renderers/EditCall.tsx";
import { GenericCall } from "@/ui/chat/tool-calls/renderers/GenericCall.tsx";
import { ReadCall } from "@/ui/chat/tool-calls/renderers/ReadCall.tsx";
import { SearchCall } from "@/ui/chat/tool-calls/renderers/SearchCall.tsx";
import { WriteCall } from "@/ui/chat/tool-calls/renderers/WriteCall.tsx";
import { toolOutputPreviewLimit } from "@/ui/chat/tool-calls/utils.ts";

export function ToolCall(props: ToolCallProps) {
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
    onOpen: response.canExpand && (!outputRef || !!chatId)
      ? () => { if (!response.disabled) void response.load(); }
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
      {response.error && <div class="-mt-1 mb-2 px-2 text-[11px] text-accent-red">{response.error}</div>}
    </>
  );
}
