import { useChatAttachment } from "@/modules/chat/hooks/useChatAttachment.ts";
import { useDisplayName } from "@/modules/users/hooks/useDisplayName.ts";
import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useMemo } from "react";
import { Code, RotateCcw } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";

import { AttachmentPreviews } from "@/modules/chat/ui/mobile/messages/AttachmentPreviews.tsx";
import { CopyButton } from "@/modules/chat/ui/mobile/messages/CopyButton.tsx";
import { Pressable } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { Div, Span } from "@/core/ui/mobile/Dom";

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
      <Span
        key={start}
        className="text-[var(--brand-text)] bg-[var(--brand-text)]/10 rounded-md px-1.5 font-semibold"
      >
        <IcoOf as={Code} className="me-1 inline-block size-3.5" />
        {name}
      </Span>,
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
  const theme = useTheme();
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
    <Div className="flex min-w-0 justify-end">
      <Div className="flex min-w-0 max-w-[92%] flex-col items-end gap-1.5">
        {hasAttachments && (
          <AttachmentPreviews paths={paths} chatId={chatId} cwd={cwd} />
        )}
        {displayText && (
          <Div
            className={`bg-[var(--bubble)] max-w-full rounded-2xl bg-[var(--bubble)] px-4 py-2.5
                    text-[15px] leading-relaxed text-ink-100
                    ${align}`}
          >
            {messageWithSkills(displayText)}
          </Div>
        )}
        {/* Who sent it and what can be done with it stay quiet until asked
            for; touch screens, with no hover, always show them. */}
        <Div className="flex max-w-full items-center gap-1">
          <Span className="min-w-0 pr-1 text-xs text-ink-400">
            {displayName || userEmail || "Unknown user"}
          </Span>
          {displayText && (
            <CopyButton text={() => displayText} label="Copy message" />
          )}
          {onRewind && (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Rewind and edit from here"
              onPress={() => onRewind(t, text)}
              hitSlop={6}
              style={({ pressed }) => ({
                flexDirection: "row",
                alignItems: "center",
                alignSelf: "center",
                gap: 6,
                height: 28,
                paddingHorizontal: 8,
                borderRadius: 8,
                backgroundColor: pressed ? theme.tintActive : "transparent",
                transform: [{ scale: pressed ? 0.965 : 1 }],
              })}
            >
              <IcoOf as={RotateCcw} className="w-3.5 h-3.5 text-ink-400" />
              <Span className="text-[12px] leading-4 text-ink-400">Rewind</Span>
            </Pressable>
          )}
        </Div>
      </Div>
    </Div>
  );
}
