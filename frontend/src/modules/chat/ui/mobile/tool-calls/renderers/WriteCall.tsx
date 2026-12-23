import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { File } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { CodeBlock } from "@/modules/chat/ui/mobile/tool-calls/CodeBlock.tsx";
import { ToolShell } from "@/modules/chat/ui/mobile/tool-calls/ToolShell.tsx";
import { Div, Span } from "@/core/ui/mobile/Dom";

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
      icon={<IcoOf as={File} className="w-4 h-4" />}
      label={
        <>
          <Span className="text-ink-300">Write</Span>{" "}
          <Span className="font-mono">{shortPath(path)}</Span>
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
        <Div
          className={`border-t border-ink-500 p-3 font-mono text-xs ${isError ? "text-accent-red" : "text-ink-300"}`}
        >
          {output}
        </Div>
      ) : null}
    </ToolShell>
  );
}
