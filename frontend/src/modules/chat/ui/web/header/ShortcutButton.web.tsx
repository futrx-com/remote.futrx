import { useRef } from "react";
import { CloseButton } from "@/core/ui/web/CloseButton.web.tsx";
import { useShortcutRules } from "@/core/hooks/useShortcutRules.ts";
import type { ChatFind } from "@/modules/chat/hooks/useChatFind.web.ts";
import { useOpenCommandPalette } from "@/modules/workspace/hooks/useOpenCommandPalette.ts";

export function ShortcutButton({
  find,
}: {
  find: Pick<ChatFind, "open" | "show" | "close">;
}) {
  const { shortcutService } = useShortcutRules();
  const openPalette = useOpenCommandPalette();
  const dialog = useRef<HTMLDialogElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = () => dialog.current?.close();
  return (
    <>
      <button
        ref={trigger}
        type="button"
        aria-label="Keyboard shortcuts"
        title="Keyboard shortcuts"
        aria-haspopup="dialog"
        onClick={() => dialog.current?.showModal()}
        className="hidden h-8 w-8 flex-none place-items-center rounded-control text-ink-300 transition-colors hover:bg-tint-strong hover:text-ink-50 md:grid"
      >
        <svg
          viewBox="0 0 24 24"
          className="size-5"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.6"
          strokeLinecap="round"
          aria-hidden="true"
        >
          <rect x="2" y="5" width="20" height="14" rx="3" />
          <path d="M6 9h.1M10 9h.1M14 9h.1M18 9h.1M6 12h.1M10 12h.1M14 12h.1M18 12h.1M8 15.3h8" />
        </svg>
      </button>
      <dialog
        ref={dialog}
        aria-label="Keyboard shortcuts"
        className="theme-menu-surface m-auto max-h-[85dvh] w-[min(28rem,92vw)] overflow-y-auto rounded-[14px] border border-line bg-ink-800 p-0 text-ink-50 shadow-2xl backdrop:bg-black/55"
        onClick={(event) => {
          if (event.target === event.currentTarget) close();
        }}
        onKeyDown={(event) => {
          if (shortcutService.isDismiss(event.nativeEvent))
            event.stopPropagation();
          if (
            shortcutService.isFind(event.nativeEvent) ||
            shortcutService.isPalette(event.nativeEvent)
          )
            close();
        }}
      >
        <div className="p-5">
          <div className="flex items-center justify-between">
            <h2 className="text-[15px] font-semibold">Keyboard shortcuts</h2>
            <CloseButton onClick={close} />
          </div>
          <ShortcutGroups
            findOpen={find.open}
            onSearch={() => {
              close();
              openPalette();
            }}
            onFind={() => {
              close();
              find.open
                ? find.close()
                : find.show(trigger.current ?? undefined);
            }}
          />
        </div>
      </dialog>
    </>
  );
}

function ShortcutGroups({
  findOpen,
  onSearch,
  onFind,
}: {
  findOpen?: boolean;
  onSearch?: () => void;
  onFind?: () => void;
}) {
  const mod =
    typeof navigator !== "undefined" &&
    /Mac|iPhone|iPad/.test(navigator.platform)
      ? "⌘"
      : "Ctrl";
  const touch =
    typeof window !== "undefined" &&
    window.matchMedia("(pointer: coarse)").matches;
  const groups: { title: string; rows: [string, string, (() => void)?][] }[] = [
    {
      title: "Search",
      rows: [
        ["Search chats and projects", mod + " K / " + mod + " P", onSearch],
        [findOpen ? "Close find in chat" : "Find in chat", mod + " F", onFind],
        ["Next match", "Enter"],
        ["Previous match", "Shift Enter"],
        ["First or last search result", "Home / End"],
      ],
    },
    {
      title: "Chat",
      rows: [
        [
          "Send or queue message",
          touch ? mod + " Enter" : "Enter / " + mod + " Enter",
        ],
        ["New line", touch ? "Enter" : "Shift Enter"],
        ["Browse skills", "/"],
        ["Stop reply when no menu is open", "Esc"],
      ],
    },
    {
      title: "Menus and pickers",
      rows: [
        ["Move selection", "↑ / ↓"],
        ["Choose selection", "Enter"],
        ["Complete skill", "Tab"],
        ["Choose model by position", mod + " 1–9"],
        ["Open tool in launcher", "Letter"],
        ["Dismiss", "Esc"],
      ],
    },
  ];
  return (
    <>
      {groups.map((group) => (
        <section key={group.title} className="mt-4 border-t border-line pt-3">
          <h3 className="mb-1 text-xs font-medium text-ink-400">
            {group.title}
          </h3>
          {group.rows.map(([label, keys, action]) => {
            const content = (
              <>
                <span>
                  {label}
                  {action && <span aria-hidden="true"> →</span>}
                </span>
                <kbd className="shrink-0 rounded-md border border-line bg-tint px-1.5 py-0.5 font-sans text-xs text-ink-300">
                  {keys}
                </kbd>
              </>
            );
            const row =
              "flex min-h-8 items-center justify-between gap-2 text-[13px]";
            return action ? (
              <button
                key={label}
                type="button"
                className={
                  row +
                  " -mx-2 w-[calc(100%+1rem)] rounded-md px-2 py-1 text-left hover:bg-tint-strong"
                }
                onClick={action}
              >
                {content}
              </button>
            ) : (
              <div key={label} className={row}>
                {content}
              </div>
            );
          })}
        </section>
      ))}
    </>
  );
}
