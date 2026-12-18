import { useTurnInsights } from "@/modules/chat/hooks/useTurnInsights.ts";
import { Edit as EditIcon } from "@/core/ui/web/icons.web.tsx";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { CodeBlock } from "@/modules/chat/ui/web/tool-calls/CodeBlock.web.tsx";
import { ToolShell } from "@/modules/chat/ui/web/tool-calls/ToolShell.web.tsx";
import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";

/** Codex's file edits: one call that can touch several files, each with a diff. */
export function PatchCall({
  input,
  output,
  outputExpanded,
  status,
  isError,
  onOpen,
  loadingResponse,
}: Omit<ToolCallProps, "name">) {
  const { turnInsightService } = useTurnInsights();
  const { shortPath } = useToolCall();
  const changes = Array.isArray(input?.changes)
    ? (input.changes as { path?: unknown; diff?: unknown }[]).filter(
        (change) => typeof change?.path === "string",
      )
    : [];
  const names = changes.map((change) => String(change.path).split("/").at(-1));
  const counted = turnInsightService.fileChanges([
    {
      kind: "tool",
      id: "patch",
      name: "Patch",
      input: input ?? {},
      status: "done",
    },
  ]);
  const added = counted.reduce((sum, file) => sum + (file.added ?? 0), 0);
  const removed = counted.reduce((sum, file) => sum + (file.removed ?? 0), 0);

  return (
    <ToolShell
      icon={<EditIcon className="w-4 h-4" />}
      label={
        <>
          <span className="text-ink-300">Edit</span>{" "}
          <span className="font-mono">{names.join(", ") || "files"}</span>
        </>
      }
      badge={
        counted.some((file) => file.added !== undefined)
          ? `+${added} −${removed}`
          : undefined
      }
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      <div className="divide-y divide-line">
        {changes.map((change, index) => (
          <div key={index}>
            <div className="bg-tint px-3 py-1 font-mono text-[11px] text-ink-300 [overflow-wrap:anywhere]">
              {shortPath(String(change.path))}
            </div>
            {typeof change.diff === "string" && change.diff && (
              <CodeBlock text={change.diff} lang="diff" />
            )}
          </div>
        ))}
        {output && (isError || outputExpanded) ? (
          <div
            className={`p-3 font-mono text-xs ${isError ? "text-accent-red" : "text-ink-300"}`}
          >
            {output}
          </div>
        ) : null}
      </div>
    </ToolShell>
  );
}
