import { useChatAttachment } from "@/modules/chat/hooks/useChatAttachment.ts";
import { useDisplayName } from "@/modules/users/hooks/useDisplayName.ts";
import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useMemo } from "react";
import { Code, RotateCcw } from "@/core/ui/web/icons.tsx";

import { AttachmentPreviews } from "@/modules/chat/ui/web/messages/AttachmentPreviews.tsx";
import { CopyButton } from "@/modules/chat/ui/web/messages/CopyButton.tsx";

// Recognize only the opening run of slash names. Keep whitespace and the
// rest of the message verbatim, including paths such as /user/documents.
function messageWithSkills(text: string) {
  const skill =
    /\s*(\/[\p{L}\p{N}_-][\p{L}\p{M}\p{N}_-]*(?::[\p{L}\p{M}\p{N}_-]+)*)(?=\s|$|[,!?;:]|\.(?:\s|$))/uy;
  const parts = [];
  let end = 0;
  for (let match = skill.exec(text); match; match = skill.exec(text)) {
    const name = match[1];
    const start = skill.lastIndex - name.length;
    parts.push(text.slice(end, start));
    parts.push(
      <mark
        key={start}
        dir="ltr"
        className="chat-skill-mention"
        title={`Skill ${name}`}
      >
        <Code className="me-1 inline-block size-3.5 align-[-0.125em]" />
        {name}
      </mark>,
    );
    end = skill.lastIndex;
  }
  if (!end) return text;
  parts.push(text.slice(end));
  return parts;
}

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
  const displayName = useDisplayName(userEmail);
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
    <div className="group flex min-w-0 justify-end">
      <div className="flex min-w-0 max-w-[92%] flex-col items-end gap-1.5 sm:max-w-[78%]">
        {hasAttachments && (
          <AttachmentPreviews paths={paths} chatId={chatId} cwd={cwd} />
        )}
        {displayText && (
          <div
            dir={dir}
            className={`codex-user-bubble max-w-full rounded-2xl bg-[var(--bubble)] px-4 py-2.5
                    text-[15px] leading-relaxed text-ink-100
                    whitespace-pre-wrap break-words [overflow-wrap:anywhere] ${align}`}
            style={{ unicodeBidi: "plaintext" }}
          >
            {messageWithSkills(displayText)}
          </div>
        )}
        {/* Who sent it and what can be done with it stay quiet until asked
            for; touch screens, with no hover, always show them. */}
        <div
          data-find-skip
          className="flex max-w-full items-center gap-1 md:opacity-0 md:transition-opacity md:group-hover:opacity-100 md:group-focus-within:opacity-100"
        >
          <span
            className="min-w-0 break-words pr-1 text-xs text-ink-400 [overflow-wrap:anywhere]"
            title={userEmail}
          >
            {displayName || userEmail || "Unknown user"}
          </span>
          {displayText && (
            <CopyButton text={() => displayText} label="Copy message" />
          )}
          {onRewind && (
            <button
              type="button"
              onClick={() => onRewind(t, text)}
              className="pressable inline-flex h-7 items-center gap-1.5 rounded-lg px-2 text-[12px] text-ink-400 hover:bg-tint-strong hover:text-ink-100"
              title="Rewind and edit from here"
            >
              <RotateCcw className="w-3.5 h-3.5" />
              Rewind
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
