import { useState } from "react";
import type { TurnFileChange } from "@/modules/chat/models/turnInsight.ts";
import { File } from "@/core/ui/web/icons.web.tsx";
import { useToolCall } from "@/modules/chat/hooks/useToolCall.ts";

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
    <section
      className="file-changes"
      aria-label="Files changed in this reply"
      data-find-skip
    >
      <header className="flex items-center gap-2 border-b border-line px-3.5 py-2 text-[12.5px]">
        <span className="font-semibold text-ink-100">
          {files.length} {files.length === 1 ? "file" : "files"} changed
        </span>
        {counted && (
          <span
            className="font-mono text-[12px] tabular-nums"
            title="Lines added and removed, summed over each edit"
          >
            <span className="text-accent-green">+{added}</span>{" "}
            <span className="text-accent-red">−{removed}</span>
          </span>
        )}
      </header>
      <ul>
        {shown.map((file) => {
          const path = shortPath(file.path);
          const slash = path.lastIndexOf("/");
          return (
            <li
              key={file.path}
              className="flex min-h-9 items-center gap-2.5 px-3.5 py-1.5 text-[12.5px]"
              title={file.path}
            >
              <File
                className="h-3.5 w-3.5 flex-none text-ink-400"
                aria-hidden="true"
              />
              <span
                className="flex min-w-0 flex-1 items-baseline gap-2"
                dir="ltr"
              >
                <span className="max-w-full flex-none truncate font-mono text-ink-100">
                  {path.slice(slash + 1)}
                </span>
                {slash > 0 && (
                  <span className="min-w-0 truncate text-[11.5px] text-ink-400">
                    {path.slice(0, slash)}
                  </span>
                )}
              </span>
              {file.added !== undefined ? (
                <span className="flex-none font-mono text-[12px] tabular-nums">
                  <span className="text-accent-green">+{file.added}</span>{" "}
                  <span className="text-accent-red">−{file.removed}</span>
                </span>
              ) : (
                <span className="flex-none text-[11.5px] text-ink-400">
                  {file.action}
                </span>
              )}
            </li>
          );
        })}
      </ul>
      {files.length > FILES_SHOWN && (
        <button
          type="button"
          onClick={() => setAll((current) => !current)}
          className="w-full border-t border-line px-3.5 py-1.5 text-left text-[12px] text-ink-400 transition-colors hover:bg-tint hover:text-ink-100"
        >
          {all ? "Show fewer files" : `Show ${files.length - FILES_SHOWN} more`}
        </button>
      )}
    </section>
  );
}
