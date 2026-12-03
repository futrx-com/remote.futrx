import { File } from "@/ui/primitives/icons.tsx";
import type { ToolCallProps } from "@/ui/chat/tool-calls/ToolCallTypes.ts";
import { CodeBlock } from "@/ui/chat/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/ui/chat/tool-calls/ToolShell.tsx";
import { READ_TOOL_OUTPUT_PREVIEW_CHARS } from "@/config/chat.ts";
import { shortPath, truncate } from "@/ui/chat/tool-calls/utils.ts";

export function ReadCall({ input, output, outputExpanded, status, isError, onOpen, loadingResponse }: Omit<ToolCallProps, "name">) {
  const path = (input?.file_path as string) ?? "";
  return (
    <ToolShell
      icon={<File class="w-4 h-4" />}
      label={<><span class="text-ink-300">Read</span> <span class="font-mono">{shortPath(path)}</span></>}
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      {output ? <CodeBlock text={outputExpanded ? output : truncate(output, READ_TOOL_OUTPUT_PREVIEW_CHARS)} /> : null}
    </ToolShell>
  );
}
