import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { TerminalIcon } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { CodeBlock } from "@/modules/chat/ui/mobile/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/modules/chat/ui/mobile/tool-calls/ToolShell.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/constants/chat.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";

export function GenericCall({
  name,
  input,
  output,
  outputExpanded,
  status,
  isError,
  onOpen,
  loadingResponse,
}: ToolCallProps) {
  const { truncate } = useToolCall();

  return (
    <ToolShell
      icon={<IcoOf as={TerminalIcon} className="w-4 h-4" />}
      label={<Span className="text-ink-300">{name}</Span>}
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      <Div className="divide-y divide-ink-500">
        {input && Object.keys(input).length > 0 && (
          <Div>
            <Div className="px-3 py-1 text-[11px] text-ink-300 bg-tint">
              Input
            </Div>
            <CodeBlock text={JSON.stringify(input, null, 2)} lang="json" />
          </Div>
        )}
        {output && (
          <Div>
            <Div className="px-3 py-1 text-[11px] text-ink-300 bg-tint">
              Output
            </Div>
            <CodeBlock
              text={
                outputExpanded
                  ? output
                  : truncate(output, DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS)
              }
            />
          </Div>
        )}
      </Div>
    </ToolShell>
  );
}
