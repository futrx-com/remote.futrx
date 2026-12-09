import { useChatAttachment } from "@/modules/chat/hooks/useChatAttachment.ts";
import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useMemo } from "preact/hooks";
import { RotateCcw } from "@/core/ui/icons.tsx";

import { AttachmentPreviews } from "@/modules/chat/ui/messages/AttachmentPreviews.tsx";
import { CopyButton } from "@/modules/chat/ui/messages/CopyButton.tsx";

export function UserMessage({
  text,
  t,
  userEmail,
  chatId,
  cwd,
  onRewind,
}: {
  text: string;
  t: number;
  userEmail?: string;
  chatId?: string;
  cwd?: string;
  onRewind?: (t: number, text: string) => void;
}) {
  const { chatAttachmentService } = useChatAttachment();
  const { getTextDirection, getTextAlignClass } = useBidi();

  // Strip the composer-injected "Attached files:" list and render the
  // uploads as preview chips instead of leaking the raw paths into the
  // message bubble. Older messages (no chatId) keep their raw text.
  const { message, paths } = useMemo(
    () => chatAttachmentService.parseAttachedPaths(text),
    [text],
  );
  const hasAttachments = paths.length > 0;
  const displayText = hasAttachments ? message : text;
  const dir = getTextDirection(displayText);
  const align = getTextAlignClass(displayText);

  return (
    <div class="group flex min-w-0 justify-end">
      <div class="flex min-w-0 max-w-[92%] flex-col items-end gap-1.5 sm:max-w-[78%]">
        {hasAttachments && (
          <AttachmentPreviews paths={paths} chatId={chatId} cwd={cwd} />
        )}
        <div
          dir={dir}
          class={`codex-user-bubble max-w-full rounded-2xl bg-[var(--bubble)] px-4 py-2.5
                    text-[15px] leading-relaxed text-ink-100
                    whitespace-pre-wrap break-words [overflow-wrap:anywhere] ${align}`}
          style={{ unicodeBidi: "plaintext" }}
        >
          {displayText}
        </div>
        {/* Who sent it and what can be done with it stay quiet until asked
            for; touch screens, with no hover, always show them. */}
        <div
          data-find-skip
          class="flex max-w-full items-center gap-1 md:opacity-0 md:transition-opacity md:group-hover:opacity-100 md:group-focus-within:opacity-100"
        >
          <span class="min-w-0 break-all pr-1 text-xs text-ink-400">
            {userEmail || "Unknown user"}
          </span>
          <CopyButton text={() => displayText} label="Copy message" />
          {onRewind && (
            <button
              type="button"
              onClick={() => onRewind(t, text)}
              class="pressable inline-flex h-7 items-center gap-1.5 rounded-lg px-2 text-[12px] text-ink-400 hover:bg-tint-strong hover:text-ink-100"
              title="Rewind and edit from here"
            >
              <RotateCcw class="w-3.5 h-3.5" />
              Rewind
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
