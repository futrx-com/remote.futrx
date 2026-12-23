import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { TerminalIcon } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { CodeBlock } from "@/modules/chat/ui/mobile/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/modules/chat/ui/mobile/tool-calls/ToolShell.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/constants/chat.ts";
import { Span } from "@/core/ui/mobile/Dom";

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
      icon={<IcoOf as={TerminalIcon} className="w-4 h-4" />}
      label={
        <Span className="font-mono text-[12.5px]">
          <Span className="text-ink-300">$ </Span>
          {truncate(command, 120)}
        </Span>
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
