import { AlertCircle, Check, Clock, Loader } from "@/core/ui/web/icons.web.tsx";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";

export function ChatStatusIndicators({
  chat,
  unread,
  className = "",
}: {
  chat: ChatMeta;
  unread: boolean;
  className?: string;
}) {
  const [Icon, label, style] = chat.running
    ? ([
        Loader,
        "In progress",
        "text-accent-blue motion-safe:animate-spin",
      ] as const)
    : chat.lastRunOutcome === "completed"
      ? ([Check, "Completed", "text-accent-green"] as const)
      : chat.lastRunOutcome === "failed"
        ? ([AlertCircle, "Failed", "text-accent-red"] as const)
        : chat.lastRunOutcome === "interrupted"
          ? ([Clock, "Interrupted", "text-ink-300"] as const)
          : ([
              null,
              chat.lastMessageAt > chat.createdAt ? "Idle" : "New chat",
              "",
            ] as const);
  const status = unread ? `${label}, Unread` : label;

  return (
    <span
      className={`inline-flex flex-none items-center gap-1.5 ${className}`}
      title={status}
    >
      {/* Idle is the normal state, so it draws nothing. */}
      {Icon && (unread || Icon !== Check) && (
        <Icon className={`h-3.5 w-3.5 ${style}`} aria-hidden="true" />
      )}
      {unread && (
        <span
          className="h-2 w-2 rounded-full bg-accent-blue"
          aria-hidden="true"
        />
      )}
      <span className="sr-only">{status}</span>
    </span>
  );
}
