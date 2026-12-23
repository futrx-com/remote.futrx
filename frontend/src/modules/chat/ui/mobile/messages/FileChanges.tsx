import { useState } from "react";
import type { TurnFileChange } from "@/modules/chat/models/turnInsight.ts";
import { File } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

const FILES_SHOWN = 4;

/** What a finished turn did to the workspace, listed under its reply. */
export function FileChanges({ files }: { files: TurnFileChange[] }) {
  const { shortPath } = useToolCall();
  const [all, setAll] = useState(false);
  if (files.length === 0) return null;
  const shown = all ? files : files.slice(0, FILES_SHOWN);
  const added = files.reduce((sum, file) => sum + (file.added ?? 0), 0);
  const removed = files.reduce((sum, file) => sum + (file.removed ?? 0), 0);
  const counted = files.some((file) => file.added !== undefined);

  return (
    <Div
      className="overflow-hidden mt-3.5 border border-line rounded-[10px]"
      label="Files changed in this reply"
    >
      <Div className="flex items-center gap-2 border-b border-line px-3.5 py-2 text-[12.5px]">
        <Span className="font-semibold text-ink-100">
          {files.length} {files.length === 1 ? "file" : "files"} changed
        </Span>
        {counted && (
          <Span className="font-mono text-[12px] tabular-nums">
            <Span className="text-accent-green">+{added}</Span>{" "}
            <Span className="text-accent-red">−{removed}</Span>
          </Span>
        )}
      </Div>
      <Div>
        {shown.map((file) => {
          const path = shortPath(file.path);
          const slash = path.lastIndexOf("/");
          return (
            <Div
              key={file.path}
              className="flex min-h-9 items-center gap-2.5 px-3.5 py-1.5 text-[12.5px]"
            >
              <IcoOf as={File} className="h-3.5 w-3.5 flex-none text-ink-400" />
              <Span className="flex min-w-0 flex-1 items-baseline gap-2">
                <Span className="max-w-full flex-none truncate font-mono text-ink-100">
                  {path.slice(slash + 1)}
                </Span>
                {slash > 0 && (
                  <Span className="min-w-0 truncate text-[11.5px] text-ink-400">
                    {path.slice(0, slash)}
                  </Span>
                )}
              </Span>
              {file.added !== undefined ? (
                <Span className="flex-none font-mono text-[12px] tabular-nums">
                  <Span className="text-accent-green">+{file.added}</Span>{" "}
                  <Span className="text-accent-red">−{file.removed}</Span>
                </Span>
              ) : (
                <Span className="flex-none text-[11.5px] text-ink-400">
                  {file.action}
                </Span>
              )}
            </Div>
          );
        })}
      </Div>
      {files.length > FILES_SHOWN && (
        <Button
          onClick={() => setAll((current) => !current)}
          className="w-full border-t border-line px-3.5 py-1.5 text-left text-[12px] text-ink-400"
        >
          {all ? "Show fewer files" : `Show ${files.length - FILES_SHOWN} more`}
        </Button>
      )}
    </Div>
  );
}
