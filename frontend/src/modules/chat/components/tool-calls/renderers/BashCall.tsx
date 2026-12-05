import { TerminalIcon } from "@/ui/icons.tsx";
import type { ToolCallProps } from "@/modules/chat/components/tool-calls/ToolCallTypes.ts";
import { CodeBlock } from "@/modules/chat/components/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/modules/chat/components/tool-calls/ToolShell.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/config/chat.ts";
import { truncate } from "@/modules/chat/components/tool-calls/utils.ts";

export function BashCall({ input, output, outputExpanded, status, isError, onOpen, loadingResponse }: Omit<ToolCallProps, "name">) {
  const command = (input?.command as string) ?? "";
  const description = (input?.description as string) ?? "";
  return (
    <ToolShell
      icon={<TerminalIcon class="w-4 h-4" />}
      label={<span class="font-mono text-[12.5px]"><span class="text-ink-300">$ </span>{truncate(command, 120)}</span>}
      badge={description ? truncate(description, 30) : undefined}
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      {output ? <CodeBlock text={outputExpanded ? output : truncate(output, DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS)} /> : null}
    </ToolShell>
  );
}
