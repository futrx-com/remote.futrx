import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { TerminalIcon } from "@/core/ui/web/icons.web.tsx";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { CodeBlock } from "@/modules/chat/ui/web/tool-calls/CodeBlock.web.tsx";
import { ToolShell } from "@/modules/chat/ui/web/tool-calls/ToolShell.web.tsx";
import { DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/constants/chat.ts";

export function SearchCall({
  name,
  input,
  output,
  outputExpanded,
  status,
  isError,
  onOpen,
  loadingResponse,
}: ToolCallProps) {
  const { shortPath, truncate } = useToolCall();

  const pattern = (input?.pattern as string) ?? (input?.query as string) ?? "";
  const path = (input?.path as string) ?? "";
  return (
    <ToolShell
      icon={<TerminalIcon className="w-4 h-4" />}
      label={
        <>
          <span className="text-ink-300">{name}</span>{" "}
          <span className="font-mono">{pattern}</span>
          {path && (
            <span className="text-ink-300 ml-1">in {shortPath(path)}</span>
          )}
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
              : truncate(output, DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS)
          }
        />
      ) : null}
    </ToolShell>
  );
}
