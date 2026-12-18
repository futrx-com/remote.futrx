import { ChatStatusIndicators } from "@/modules/workspace/ui/web/ChatStatusIndicators.web.tsx";
import type { SearchHit } from "@/modules/workspace/models/search.ts";
import { useRelativeTime } from "@/modules/workspace/hooks/useRelativeTime.ts";
import { HighlightedText } from "@/core/ui/web/HighlightedText.web.tsx";
import { CornerDownLeft, Folder } from "@/core/ui/web/icons.web.tsx";

/**
 * One ranked result in the palette. The sidebar's `SearchResultRow` shows the
 * same hit for a surface you browse; this one is sized for a surface you drive
 * from the keyboard, so it carries the Enter affordance and says why it matched
 * rather than the chat's model and age.
 *
 * `active` is the keyboard cursor, not the open chat -- the palette highlights
 * where Enter would land.
 */
export function PaletteResultRow({
  hit,
  active,
  reason,
  onActivate,
  onSelect,
}: {
  hit: SearchHit;
  active: boolean;
  /** Why this chat matched, or null when its title already shows it. */
  reason: string | null;
  /** The pointer moved onto the row: take the keyboard cursor with it. */
  onActivate: () => void;
  onSelect: () => void;
}) {
  const chat = hit.doc.chat;
  const activityAge = useRelativeTime(chat.lastMessageAt);

  return (
    <button
      type="button"
      // The palette's scroll-into-view looks the cursor up by this attribute.
      data-active={active ? "true" : "false"}
      onMouseMove={onActivate}
      onClick={onSelect}
      className={`flex w-full items-start gap-2.5 rounded-card px-3 py-2 text-left transition-colors
              ${active ? "bg-accent-blue/[0.14]" : "hover:bg-tint"}`}
    >
      <ChatStatusIndicators
        chat={chat}
        unread={hit.doc.unread}
        className="mt-0.5"
      />

      <span className="min-w-0 flex-1">
        <HighlightedText
          text={chat.title || "Untitled"}
          spans={hit.titleSpans}
          className={`block truncate text-[13.5px] leading-snug ${
            active ? "text-ink-50" : "text-ink-100"
          }`}
        />
        <span className="mt-0.5 flex items-center gap-1.5 text-[11px] text-ink-400">
          {hit.doc.project ? (
            <>
              <Folder className="h-3 w-3 flex-none" />
              <span className="truncate">{hit.doc.project.name}</span>
            </>
          ) : (
            <span className="truncate">Unassigned</span>
          )}
          <span aria-hidden="true">·</span>
          <span className="flex-none">{activityAge}</span>
          {reason && (
            <>
              <span aria-hidden="true">·</span>
              <span className="truncate text-ink-500">{reason}</span>
            </>
          )}
        </span>
      </span>

      {active && (
        <CornerDownLeft className="mt-1 h-3.5 w-3.5 flex-none text-accent-blue" />
      )}
    </button>
  );
}
