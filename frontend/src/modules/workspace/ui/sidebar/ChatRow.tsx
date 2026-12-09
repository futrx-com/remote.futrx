import { useShortcutRules } from "@/core/hooks/useShortcutRules.ts";
import { useRelativeTimeFormat } from "@/modules/workspace/hooks/useRelativeTimeFormat.ts";
import type { ComponentChildren } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { CHAT_TITLE_MAX_LENGTH } from "@/modules/chat/constants/chat.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { Edit, Eye, EyeOff, GitFork, Loader, Trash } from "@/core/ui/icons.tsx";
import { RowMenu } from "@/modules/workspace/ui/sidebar/RowMenu.tsx";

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
  onDelete: (event: Event) => void;
  onToggleUnread: (event: Event) => void;
  onFork: (event: Event) => void;
  onRename: (title: string) => void;
  /** Extra context ahead of the status marker, such as a project badge. */
  leading?: ComponentChildren;
}) {
  const { shortcutService } = useShortcutRules();
  const { relativeTimeService } = useRelativeTimeFormat();

  const rawUnread = (chat.lastMessageAt || 0) > (chat.lastReadAt || 0);
  const unread = !active && !chat.running && rawUnread;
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

  function startEditing(event: Event) {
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

  function onEditKeyDown(event: KeyboardEvent) {
    if (event.key === "Enter" && !event.isComposing) {
      event.preventDefault();
      finishEditing(true);
    } else if (shortcutService.isDismiss(event)) {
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
      class="group sidebar-row min-h-8"
      data-active={active ? "true" : "false"}
      data-unread={unread ? "true" : "false"}
    >
      {editing ? (
        <div class="flex min-w-0 flex-1 items-center gap-2 py-3 pl-2 pr-1">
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
            class="h-6 min-w-0 flex-1 rounded-md border border-accent-blue/60 bg-inset px-1.5
                   text-sm leading-5 text-ink-50 focus:outline-none"
          />
        </div>
      ) : (
        <button
          type="button"
          onClick={onSelect}
          onDblClick={startEditing}
          aria-current={active ? "page" : undefined}
          class="sidebar-chat-select flex min-w-0 flex-1 items-center gap-2 self-stretch py-1 ps-2.5 pe-1.5 text-start"
        >
          <span
            dir="auto"
            class={`min-w-0 flex-1 truncate text-sm leading-5
                    ${active ? "font-medium text-ink-50" : unread ? "font-medium text-ink-50" : "text-ink-200"}`}
          >
            {chat.title || "Untitled"}
          </span>
          {leading}
          {chat.running ? (
            <Loader
              class="h-3.5 w-3.5 flex-none animate-spin text-accent-blue"
              aria-label="Working"
            />
          ) : unread ? (
            <span
              class="h-2 w-2 flex-none rounded-full bg-accent-blue"
              title="Unread"
            />
          ) : null}
        </button>
      )}

      {/* Age hands its slot to the row menu on hover; touch screens, with no
          hover, always show the menu. */}
      {!editing && (
        <>
          <span
            class="sidebar-chat-age pointer-events-none hidden flex-none pr-2.5 text-xs tabular-nums text-ink-400
                   md:block md:group-hover:hidden md:group-focus-within:hidden"
            title={relativeTimeService.ago(chat.lastMessageAt)}
          >
            {relativeTimeService.shortAgo(chat.lastMessageAt)}
          </span>
          <div class="sidebar-chat-actions flex flex-none pr-0.5 md:hidden md:group-hover:flex md:group-focus-within:flex md:has-[[aria-expanded=true]]:flex">
            <RowMenu
              label={`Actions for ${title}`}
              items={[
                {
                  label: "Rename",
                  icon: <Edit class="h-3.5 w-3.5" />,
                  onSelect: startEditing,
                },
                {
                  label: rawUnread ? "Mark as read" : "Mark as unread",
                  icon: rawUnread ? (
                    <Eye class="h-3.5 w-3.5" />
                  ) : (
                    <EyeOff class="h-3.5 w-3.5" />
                  ),
                  onSelect: onToggleUnread,
                },
                {
                  label: "Fork chat",
                  icon: <GitFork class="h-3.5 w-3.5" />,
                  onSelect: onFork,
                },
                {
                  label: "Delete",
                  icon: <Trash class="h-3.5 w-3.5" />,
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
