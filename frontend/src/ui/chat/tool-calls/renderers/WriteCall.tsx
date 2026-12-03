import { File } from "@/ui/primitives/icons.tsx";
import type { ToolCallProps } from "@/ui/chat/tool-calls/ToolCallTypes.ts";
import { CodeBlock } from "@/ui/chat/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/ui/chat/tool-calls/ToolShell.tsx";
import { shortPath, truncate } from "@/ui/chat/tool-calls/utils.ts";

export function WriteCall({ input, output, outputExpanded, status, isError, onOpen, loadingResponse }: Omit<ToolCallProps, "name">) {
  const path = (input?.file_path as string) ?? "";
  const content = (input?.content as string) ?? "";
  return (
    <ToolShell
      icon={<File class="w-4 h-4" />}
      label={<><span class="text-ink-300">Write</span> <span class="font-mono">{shortPath(path)}</span></>}
      badge={`${content.split("\n").length} lines`}
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      <CodeBlock text={truncate(content, 8000)} />
      {output && (isError || outputExpanded) ? (
        <div class={`border-t border-ink-500 p-3 font-mono text-xs ${isError ? "text-accent-red" : "text-ink-300"}`}>{output}</div>
      ) : null}
    </ToolShell>
  );
}
