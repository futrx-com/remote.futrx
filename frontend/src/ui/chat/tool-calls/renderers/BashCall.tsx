import { TerminalIcon } from "@/ui/primitives/icons.tsx";
import type { ToolCallProps } from "@/ui/chat/tool-calls/ToolCallTypes.ts";
import { CodeBlock } from "@/ui/chat/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/ui/chat/tool-calls/ToolShell.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/config/chat.ts";
import { truncate } from "@/ui/chat/tool-calls/utils.ts";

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
