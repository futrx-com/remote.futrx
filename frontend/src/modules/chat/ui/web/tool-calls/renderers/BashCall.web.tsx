import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { TerminalIcon } from "@/core/ui/web/icons.web.tsx";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { CodeBlock } from "@/modules/chat/ui/web/tool-calls/CodeBlock.web.tsx";
import { ToolShell } from "@/modules/chat/ui/web/tool-calls/ToolShell.web.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/constants/chat.ts";

export function BashCall({
  input,
  output,
  outputExpanded,
  status,
  isError,
  onOpen,
  loadingResponse,
}: Omit<ToolCallProps, "name">) {
  const { truncate } = useToolCall();

  const command = (input?.command as string) ?? "";
  const description = (input?.description as string) ?? "";
  return (
    <ToolShell
      icon={<TerminalIcon className="w-4 h-4" />}
      label={
        <span className="font-mono text-[12.5px]">
          <span className="text-ink-300">$ </span>
          {truncate(command, 120)}
        </span>
      }
      badge={description ? truncate(description, 30) : undefined}
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      {output ? (
        <CodeBlock
          text={
            outputExpanded
              ? output
              : truncate(output, DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS)
          }
        />
      ) : null}
    </ToolShell>
  );
}
