import { HighlightedText } from "@/core/ui/mobile/HighlightedText";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { modelShortLabel } from "@/modules/chat/constants/chat";
import { useRelativeTime } from "@/modules/workspace/hooks/useRelativeTime";
import type { SearchHit } from "@/modules/workspace/models/search";
import { ChatStatusIndicators } from "@/modules/workspace/ui/mobile/ChatStatusIndicators";

export function SearchResultRow({
  hit,
  active,
  reason,
  onSelect,
}: {
  hit: SearchHit;
  active: boolean;
  reason: string | null;
  onSelect: () => void;
}) {
  const { chat, project, unread } = hit.doc;
  const activityAge = useRelativeTime(chat.lastMessageAt);
  return (
    <Button
      onClick={onSelect}
      accessibilityState={{ selected: active }}
      className={`flex min-h-11 w-full items-start gap-2 rounded-control px-2 py-1.5 ${active ? "bg-tint-active" : "hover:bg-tint"}`}
    >
      <ChatStatusIndicators chat={chat} unread={!active && unread} />
      <Div className="min-w-0 flex-1">
        <HighlightedText
          text={chat.title || "Untitled"}
          spans={hit.titleSpans}
          lines={1}
          className={`text-[13px] leading-snug ${active ? "font-medium text-ink-50" : "text-ink-100"}`}
        />
        <Div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-ink-400">
          <Ico name="Folder" className="h-3 w-3" />
          <Span className="shrink truncate">
            {project?.name ?? "Unassigned"}
          </Span>
          <Span className="rounded bg-tint px-1 py-0.5 text-[10px]">
            {modelShortLabel(chat.model)}
          </Span>
          <Ico name="Clock" className="h-3 w-3" />
          <Span>{activityAge}</Span>
        </Div>
        {reason && (
          <Span className="mt-0.5 truncate text-[11px] text-accent-blue/80">{`Matched ${reason}`}</Span>
        )}
      </Div>
    </Button>
  );
}
