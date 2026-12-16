import { useToolCall } from "@/modules/chat/hooks/web/useToolCall.web.ts";
import { File } from "@/core/ui/web/icons.web.tsx";
import type { ToolCallProps } from "@/modules/chat/models/web/toolCalls.web.ts";
import { CodeBlock } from "@/modules/chat/ui/web/tool-calls/CodeBlock.web.tsx";
import { ToolShell } from "@/modules/chat/ui/web/tool-calls/ToolShell.web.tsx";
import { READ_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/constants/chat.ts";

export function ReadCall({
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
  return (
    <ToolShell
      icon={<File class="w-4 h-4" />}
      label={
        <>
          <span class="text-ink-300">Read</span>{" "}
          <span class="font-mono">{shortPath(path)}</span>
        </>
      }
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
              : truncate(output, READ_TOOL_OUTPUT_PREVIEW_CHARS)
          }
        />
      ) : null}
    </ToolShell>
  );
}
