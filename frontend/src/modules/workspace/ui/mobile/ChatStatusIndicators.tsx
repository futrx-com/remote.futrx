import { Div } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { ChatMeta } from "@/modules/chat/models/chat";

export function ChatStatusIndicators({
  chat,
  unread,
}: {
  chat: ChatMeta;
  unread: boolean;
}) {
  const [icon, style] = chat.running
    ? (["Loader", "text-accent-blue animate-spin"] as const)
    : chat.lastRunOutcome === "completed"
      ? (["Check", "text-accent-green"] as const)
      : chat.lastRunOutcome === "failed"
        ? (["AlertCircle", "text-accent-red"] as const)
        : chat.lastRunOutcome === "interrupted"
          ? (["Clock", "text-ink-300"] as const)
          : ([null, ""] as const);
  return (
    <Div className="flex flex-none items-center gap-1.5">
      {icon && (unread || icon !== "Check") && (
        <Ico name={icon} className={`h-3.5 w-3.5 ${style}`} />
      )}
      {unread && <Div className="h-2 w-2 rounded-full bg-accent-blue" />}
    </Div>
  );
}
