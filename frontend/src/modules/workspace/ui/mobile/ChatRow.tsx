import { useState } from "react";
import { Div, Button, Span, Input } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { RowMenu } from "@/modules/workspace/ui/mobile/RowMenu";
import { useRelativeTimeFormat } from "@/modules/workspace/hooks/useRelativeTimeFormat";
import { CHAT_TITLE_MAX_LENGTH } from "@/modules/chat/constants/chat";
import type { ChatMeta } from "@/modules/chat/models/chat";

export interface ChatActions {
  onSelectChat: (chatId: string) => void;
  onDeleteChat: (chat: ChatMeta) => void;
  onToggleChatUnread: (chat: ChatMeta) => void;
  onForkChat: (chat: ChatMeta) => void;
  onRenameChat: (chat: ChatMeta, title: string) => void;
}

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

export function ChatRow({
  chat,
  active,
  nested,
  actions,
}: {
  chat: ChatMeta;
  active: boolean;
  /** Indented under a project. */
  nested?: boolean;
  actions: ChatActions;
}) {
  const { relativeTimeService } = useRelativeTimeFormat();
  const rawUnread = (chat.lastMessageAt || 0) > (chat.lastReadAt || 0);
  const unread = !active && rawUnread;
  const [draft, setDraft] = useState<string>();
  const editing = draft !== undefined;

  function finish(save: boolean) {
    if (draft === undefined) return;
    setDraft(undefined);
    if (save) actions.onRenameChat(chat, draft);
  }

  return (
    <Div
      className={`flex items-center rounded-lg min-h-[34px] max-md:min-h-11 hover:bg-tint ${active ? "bg-tint-active" : ""}`}
    >
      {editing ? (
        <Div
          className={`flex min-w-0 flex-1 items-center py-1.5 pr-1 ${nested ? "pl-3.5" : "pl-2"}`}
        >
          <Input
            autoFocus
            selectTextOnFocus
            value={draft}
            onChangeText={setDraft}
            maxLength={CHAT_TITLE_MAX_LENGTH}
            accessibilityLabel="Chat name"
            onSubmitEditing={() => finish(true)}
            onBlur={() => finish(true)}
            onKeyPress={(event) => {
              if (event.nativeEvent.key === "Escape") finish(false);
            }}
            className="h-6 flex-1 rounded-md border border-accent-blue/60 bg-inset px-1.5 text-sm text-ink-50"
          />
        </Div>
      ) : (
        <Button
          onClick={() => actions.onSelectChat(chat.id)}
          aria-selected={active}
          className={`flex min-w-0 flex-1 items-center gap-2 self-stretch py-1 pr-1.5 ${nested ? "pl-3.5" : "pl-2.5"}`}
        >
          <Span
            className={`min-w-0 flex-1 truncate text-sm leading-5 ${
              active
                ? "font-semibold text-ink-50"
                : unread
                  ? "font-medium text-ink-50"
                  : nested
                    ? "text-ink-300"
                    : "text-ink-200"
            }`}
          >
            {chat.title || "Untitled"}
          </Span>
          <ChatStatusIndicators chat={chat} unread={unread} />
        </Button>
      )}
      {!editing && (
        <Div className="flex flex-none items-center pr-0.5">
          {!active && (
            <Span className="hidden md:flex pr-1 text-xs tabular-nums text-ink-400">
              {relativeTimeService.shortAgo(chat.lastMessageAt)}
            </Span>
          )}
          <RowMenu
            label={`Actions for ${chat.title || "chat"}`}
            items={[
              {
                label: "Rename",
                icon: "Edit",
                onSelect: () => setDraft(chat.title || ""),
              },
              {
                label: rawUnread ? "Mark as read" : "Mark as unread",
                icon: rawUnread ? "Eye" : "EyeOff",
                onSelect: () => actions.onToggleChatUnread(chat),
              },
              {
                label: "Fork chat",
                icon: "GitFork",
                onSelect: () => actions.onForkChat(chat),
              },
              {
                label: "Delete",
                icon: "Trash",
                danger: true,
                onSelect: () => actions.onDeleteChat(chat),
              },
            ]}
          />
        </Div>
      )}
    </Div>
  );
}
