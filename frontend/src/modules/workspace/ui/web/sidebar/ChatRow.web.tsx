import type {
  KeyboardEvent as ReactKeyboardEvent,
  SyntheticEvent,
} from "react";
import { ChatStatusIndicators } from "@/modules/workspace/ui/web/ChatStatusIndicators.web.tsx";
import { useShortcutRules } from "@/core/hooks/useShortcutRules.ts";
import { useRelativeTimeFormat } from "@/modules/workspace/hooks/useRelativeTimeFormat.ts";
import { type ReactNode } from "react";
import { useEffect, useRef, useState } from "react";
import { CHAT_TITLE_MAX_LENGTH } from "@/modules/chat/constants/chat.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { Edit, Eye, EyeOff, GitFork, Trash } from "@/core/ui/web/icons.web.tsx";
import { RowMenu } from "@/modules/workspace/ui/web/sidebar/RowMenu.web.tsx";

export function ChatRow({
  chat,
  active,
  onSelect,
  onDelete,
  onToggleUnread,
  onFork,
  onRename,
  leading,
}: {
  chat: ChatMeta;
  active: boolean;
  onSelect: () => void;
  onDelete: (event: SyntheticEvent) => void;
  onToggleUnread: (event: SyntheticEvent) => void;
  onFork: (event: SyntheticEvent) => void;
  onRename: (title: string) => void;
  /** Extra context ahead of the status marker, such as a project badge. */
  leading?: ReactNode;
}) {
  const { shortcutService } = useShortcutRules();
  const { relativeTimeService } = useRelativeTimeFormat();

  const rawUnread = (chat.lastMessageAt || 0) > (chat.lastReadAt || 0);
  const unread = !active && rawUnread;
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  // Enter and Escape end the edit by unmounting the input, and a blur can
  // follow; this keeps that blur from saving twice or undoing a cancel.
  const finished = useRef(false);

  useEffect(() => {
    if (!editing) return;
    inputRef.current?.focus();
    inputRef.current?.select();
  }, [editing]);

  function startEditing(event: SyntheticEvent) {
    event.stopPropagation();
    finished.current = false;
    setDraft(chat.title || "");
    setEditing(true);
  }

  function finishEditing(save: boolean) {
    if (finished.current) return;
    finished.current = true;
    // Read the field itself: a paste followed at once by Enter can land before
    // the draft state has re-rendered, and the save would drop it.
    const value = inputRef.current?.value ?? draft;
    setEditing(false);
    if (save) onRename(value);
  }

  function onEditKeyDown(event: ReactKeyboardEvent) {
    if (event.key === "Enter" && !event.nativeEvent.isComposing) {
      event.preventDefault();
      finishEditing(true);
    } else if (shortcutService.isDismiss(event.nativeEvent)) {
      // Answer Escape here so it cancels the rename rather than also closing
      // whatever surface holds the sidebar.
      event.preventDefault();
      event.stopPropagation();
      finishEditing(false);
    }
  }

  const title = chat.title || "chat";

  return (
    <div
      className="group sidebar-row min-h-8"
      data-active={active ? "true" : "false"}
      data-unread={unread ? "true" : "false"}
    >
      {editing ? (
        <div className="sidebar-chat-edit flex min-w-0 flex-1 items-center gap-2 py-3 pl-2 pr-1">
          <input
            ref={inputRef}
            value={draft}
            maxLength={CHAT_TITLE_MAX_LENGTH}
            aria-label="Chat name"
            onInput={(event) =>
              setDraft((event.currentTarget as HTMLInputElement).value)
            }
            onKeyDown={onEditKeyDown}
            onBlur={() => finishEditing(true)}
            className="h-6 min-w-0 flex-1 rounded-md border border-accent-blue/60 bg-inset px-1.5
                   text-sm leading-5 text-ink-50 focus:outline-none"
          />
        </div>
      ) : (
        <button
          type="button"
          onClick={onSelect}
          onDoubleClick={startEditing}
          aria-current={active ? "page" : undefined}
          className="sidebar-chat-select flex min-w-0 flex-1 items-center gap-2 self-stretch py-1 ps-2.5 pe-1.5 text-start"
        >
          <span
            dir="auto"
            className={`min-w-0 flex-1 truncate text-sm leading-5
                    ${active ? "font-medium text-ink-50" : unread ? "font-medium text-ink-50" : "text-ink-200"}`}
          >
            {chat.title || "Untitled"}
          </span>
          {leading}
          <ChatStatusIndicators chat={chat} unread={unread} />
        </button>
      )}

      {/* Age and the row menu wait for hover; touch screens, with no hover,
          always show the menu. */}
      {!editing && (
        <>
          <span
            className="sidebar-chat-age pointer-events-none hidden flex-none pr-2.5 text-xs tabular-nums text-ink-400
                   md:group-hover:block md:group-focus-within:block"
            title={relativeTimeService.ago(chat.lastMessageAt)}
          >
            {relativeTimeService.shortAgo(chat.lastMessageAt)}
          </span>
          <div className="sidebar-chat-actions flex flex-none pr-0.5 md:hidden md:group-hover:flex md:group-focus-within:flex md:has-[[aria-expanded=true]]:flex">
            <RowMenu
              label={`Actions for ${title}`}
              items={[
                {
                  label: "Rename",
                  icon: <Edit className="h-3.5 w-3.5" />,
                  onSelect: startEditing,
                },
                {
                  label: rawUnread ? "Mark as read" : "Mark as unread",
                  icon: rawUnread ? (
                    <Eye className="h-3.5 w-3.5" />
                  ) : (
                    <EyeOff className="h-3.5 w-3.5" />
                  ),
                  onSelect: onToggleUnread,
                },
                {
                  label: "Fork chat",
                  icon: <GitFork className="h-3.5 w-3.5" />,
                  onSelect: onFork,
                },
                {
                  label: "Delete",
                  icon: <Trash className="h-3.5 w-3.5" />,
                  danger: true,
                  onSelect: onDelete,
                },
              ]}
            />
          </div>
        </>
      )}
    </div>
  );
}
