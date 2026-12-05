import { TerminalIcon } from "@/ui/icons.tsx";
import type { ToolCallProps } from "@/modules/chat/components/tool-calls/ToolCallTypes.ts";
import { CodeBlock } from "@/modules/chat/components/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/modules/chat/components/tool-calls/ToolShell.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/config/chat.ts";
import { shortPath, truncate } from "@/modules/chat/components/tool-calls/utils.ts";

export function SearchCall({ name, input, output, outputExpanded, status, isError, onOpen, loadingResponse }: ToolCallProps) {
  const pattern = (input?.pattern as string) ?? (input?.query as string) ?? "";
  const path = (input?.path as string) ?? "";
  return (
    <ToolShell
      icon={<TerminalIcon class="w-4 h-4" />}
      label={
        <>
          <span class="text-ink-300">{name}</span>{" "}
          <span class="font-mono">{pattern}</span>
          {path && <span class="text-ink-300 ml-1">in {shortPath(path)}</span>}
        </>
      }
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
