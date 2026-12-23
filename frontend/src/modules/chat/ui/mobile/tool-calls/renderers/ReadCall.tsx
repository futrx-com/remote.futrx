import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { File } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { CodeBlock } from "@/modules/chat/ui/mobile/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/modules/chat/ui/mobile/tool-calls/ToolShell.tsx";
import { READ_TOOL_OUTPUT_PREVIEW_CHARS } from "@/modules/chat/constants/chat.ts";
import { Span } from "@/core/ui/mobile/Dom";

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
      icon={<IcoOf as={File} className="w-4 h-4" />}
      label={
        <>
          <Span className="text-ink-300">Read</Span>{" "}
          <Span className="font-mono">{shortPath(path)}</Span>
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
