import { useToolCall } from "@/modules/chat/hooks/web/useToolCall.web.ts";
import { File } from "@/core/ui/web/icons.web.tsx";
import type { ToolCallProps } from "@/modules/chat/models/web/toolCalls.web.ts";
import { CodeBlock } from "@/modules/chat/ui/web/tool-calls/CodeBlock.web.tsx";
import { ToolShell } from "@/modules/chat/ui/web/tool-calls/ToolShell.web.tsx";

export function WriteCall({
  input,
  output,
  outputExpanded,
  status,
  isError,
  onOpen,
  loadingResponse,
}: Omit<ToolCallProps, "name">) {
  const { shortPath, truncate } = useToolCall();

  const path = (input?.file_path as string) ?? "";
  const content = (input?.content as string) ?? "";
  return (
    <ToolShell
      icon={<File class="w-4 h-4" />}
      label={
        <>
          <span class="text-ink-300">Write</span>{" "}
          <span class="font-mono">{shortPath(path)}</span>
        </>
      }
      badge={
        content.split("\n").length === 1
          ? "1 line"
          : `${content.split("\n").length} lines`
      }
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      <CodeBlock text={truncate(content, 8000)} />
      {output && (isError || outputExpanded) ? (
        <div
          class={`border-t border-ink-500 p-3 font-mono text-xs ${isError ? "text-accent-red" : "text-ink-300"}`}
        >
          {output}
        </div>
      ) : null}
    </ToolShell>
  );
}
