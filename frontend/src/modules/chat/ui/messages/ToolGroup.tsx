import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";
import { TerminalIcon } from "@/core/ui/icons.tsx";
import { ToolCall } from "@/modules/chat/ui/tool-calls/ToolCall.tsx";
import { ToolShell } from "@/modules/chat/ui/tool-calls/ToolShell.tsx";

type ToolPart = Extract<AssistantMessagePart, { kind: "tool" }>;

export function ToolGroup({
  parts,
  startIndex,
  chatId,
  onAnswerQuestion,
}: {
  parts: ToolPart[];
  startIndex: number;
  chatId?: string;
  onAnswerQuestion?: (text: string) => boolean;
}) {
  const { plural } = useTextFormat();

  const status = parts.some((part) => part.status === "running")
    ? "running"
    : "done";
  const isError = parts.some((part) => part.isError);
  const count = parts.length;
  const label = `${count} ${plural(count, "tool")} used`;

  return (
    <ToolShell
      icon={<TerminalIcon class="w-4 h-4" />}
      label={<span class="font-medium">{label}</span>}
      status={status}
      isError={isError}
    >
      <div class="codex-tool-group-list p-2">
        {parts.map((part, offset) => (
          <ToolCall
            key={part.id || `${startIndex}-${offset}`}
            toolUseId={part.id}
            chatId={chatId}
            name={part.name}
            input={part.input}
            output={part.output}
            outputRef={part.outputRef}
            outputBytes={part.outputBytes}
            outputTruncated={part.outputTruncated}
            isError={part.isError}
            status={part.status}
            onAnswerQuestion={onAnswerQuestion}
          />
        ))}
      </div>
    </ToolShell>
  );
}
