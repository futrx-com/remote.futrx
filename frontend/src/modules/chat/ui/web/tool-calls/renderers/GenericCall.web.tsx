import { useToolCall } from "@/modules/chat/hooks/web/useToolCall.web.ts";
import { TerminalIcon } from "@/core/ui/web/icons.web.tsx";
import type { ToolCallProps } from "@/modules/chat/models/web/toolCalls.web.ts";
import { CodeBlock } from "@/modules/chat/ui/web/tool-calls/CodeBlock.web.tsx";
import { ToolShell } from "@/modules/chat/ui/web/tool-calls/ToolShell.web.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/constants/chat.ts";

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
      icon={<TerminalIcon class="w-4 h-4" />}
      label={<span class="text-ink-300">{name}</span>}
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      <div class="divide-y divide-ink-500">
        {input && Object.keys(input).length > 0 && (
          <div>
            <div class="px-3 py-1 text-[11px] text-ink-300 bg-tint">Input</div>
            <CodeBlock text={JSON.stringify(input, null, 2)} lang="json" />
          </div>
        )}
        {output && (
          <div>
            <div class="px-3 py-1 text-[11px] text-ink-300 bg-tint">Output</div>
            <CodeBlock
              text={
                outputExpanded
                  ? output
                  : truncate(output, DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS)
              }
            />
          </div>
        )}
      </div>
    </ToolShell>
  );
}
