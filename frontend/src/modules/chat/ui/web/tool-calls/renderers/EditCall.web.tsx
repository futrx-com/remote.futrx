import { useDiff } from "@/modules/chat/hooks/useDiff.ts";
import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { useEffect, useMemo, useRef } from "react";

import { Edit as EditIcon } from "@/core/ui/web/icons.web.tsx";
import type { ToolCallProps } from "@/modules/chat/models/toolCalls.ts";
import { ToolShell } from "@/modules/chat/ui/web/tool-calls/ToolShell.web.tsx";

export function EditCall({
  input,
  output,
  outputRef,
  outputExpanded,
  status,
  isError,
  onOpen,
  loadingResponse,
}: Omit<ToolCallProps, "name">) {
  const { diffService } = useDiff();
  const { shortPath } = useToolCall();

  const path = (input?.file_path as string) ?? "";
  const oldStr = (input?.old_string as string) ?? "";
  const newStr = (input?.new_string as string) ?? "";
  const edits =
    (input?.edits as Array<{ old_string: string; new_string: string }>) ?? null;

  const patches = useMemo(() => {
    if (edits && Array.isArray(edits)) {
      return edits.map((edit) =>
        diffService.lines(edit.old_string ?? "", edit.new_string ?? ""),
      );
    }
    return [diffService.lines(oldStr, newStr)];
  }, [oldStr, newStr, edits]);
  const loadedRef = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (outputRef && onOpen && loadedRef.current !== outputRef) {
      loadedRef.current = outputRef;
      onOpen();
    }
  }, [outputRef, onOpen]);

  return (
    <ToolShell
      icon={<EditIcon className="w-4 h-4" />}
      label={
        <>
          <span className="text-ink-300">Edit</span>{" "}
          <span className="font-mono">{shortPath(path)}</span>
        </>
      }
      badge={edits ? `${edits.length} edits` : undefined}
      status={status}
      isError={isError}
      revealSignal={outputExpanded}
      onOpen={onOpen}
      loadingResponse={loadingResponse}
    >
      <div className="divide-y divide-ink-500">
        {patches.map((parts, index) => (
          <pre
            key={index}
            className="overflow-x-auto touch-scroll-x p-3 text-[12.5px] leading-relaxed font-mono"
          >
            {parts.map((part, partIndex) => (
              <span
                key={partIndex}
                className={
                  part.added
                    ? "block bg-accent-green/15 text-accent-green"
                    : part.removed
                      ? "block bg-accent-red/15 text-accent-red line-through"
                      : "block text-ink-200"
                }
              >
                {(part.added ? "+ " : part.removed ? "- " : "  ") +
                  part.value.replace(/\n$/, "")}
              </span>
            ))}
          </pre>
        ))}
      </div>
      {output && (isError || outputExpanded) ? (
        <div
          className={`p-3 font-mono text-xs ${isError ? "text-accent-red" : "text-ink-300"}`}
        >
          {output}
        </div>
      ) : null}
    </ToolShell>
  );
}
