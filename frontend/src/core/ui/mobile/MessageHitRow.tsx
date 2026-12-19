import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import {
  useChatFindSender,
  type ChatFindSenderRole,
} from "@/core/hooks/useChatFindSender";
import { useSearchExcerpt } from "@/core/hooks/useSearchExcerpt";
import { useTimeFormat } from "@/core/hooks/useTimeFormat";
import type { ConversationSearchHit } from "@/core/models/conversationSearch";
import { HighlightedText } from "@/core/ui/mobile/HighlightedText";

const avatar = {
  user: ["MessageSquare", "bg-accent-blue/15 text-accent-blue"],
  agent: ["Bot", "bg-tint-strong text-ink-200"],
  tool: ["TerminalIcon", "bg-tint-strong text-ink-300"],
  error: ["AlertCircle", "bg-accent-red/15 text-accent-red"],
} as const satisfies Record<ChatFindSenderRole, readonly [string, string]>;

export function MessageHitRow({
  hit,
  context,
  selected = false,
  onSelect,
}: {
  hit: ConversationSearchHit;
  context?: string;
  selected?: boolean;
  onSelect: () => void;
}) {
  const { chatFindSenderService } = useChatFindSender();
  const { searchExcerptService } = useSearchExcerpt();
  const { formatMonthDayTime } = useTimeFormat();
  const sender = chatFindSenderService.describe(hit.kind);
  const excerpt = searchExcerptService.focus(hit.text, hit.highlights, 48);
  const [icon, iconClass] = avatar[sender.role];
  return (
    <Button
      onClick={onSelect}
      accessibilityState={{ selected }}
      className={`flex w-full items-start gap-2.5 rounded-control border px-2.5 py-2 ${selected ? "border-accent-blue/40 bg-accent-blue/[0.08]" : "border-transparent hover:bg-tint-strong"}`}
    >
      <Div
        className={`grid h-7 w-7 place-items-center rounded-full ${iconClass}`}
      >
        <Ico name={icon} className="h-3.5 w-3.5" />
      </Div>
      <Div className="min-w-0 flex-1">
        <Div className="flex items-center justify-between gap-2">
          <Span className="shrink truncate text-[12.5px] font-semibold text-ink-100">
            {sender.label}
          </Span>
          <Span className="text-[11px] tabular-nums text-ink-400">
            {formatMonthDayTime(hit.t)}
          </Span>
        </Div>
        {context && (
          <Span className="truncate text-[11px] text-ink-400">{context}</Span>
        )}
        <HighlightedText
          text={excerpt.text}
          spans={excerpt.spans}
          lines={3}
          className="mt-0.5 text-[12.5px] leading-snug text-ink-200"
        />
      </Div>
    </Button>
  );
}
