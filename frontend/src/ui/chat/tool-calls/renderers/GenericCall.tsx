import { TerminalIcon } from "@/ui/primitives/icons.tsx";
import type { ToolCallProps } from "@/ui/chat/tool-calls/ToolCallTypes.ts";
import { CodeBlock } from "@/ui/chat/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/ui/chat/tool-calls/ToolShell.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/config/chat.ts";
import { truncate } from "@/ui/chat/tool-calls/utils.ts";

export function GenericCall({ name, input, output, outputExpanded, status, isError, onOpen, loadingResponse }: ToolCallProps) {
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
            <CodeBlock text={outputExpanded ? output : truncate(output, DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS)} />
          </div>
        )}
      </div>
    </ToolShell>
  );
}
