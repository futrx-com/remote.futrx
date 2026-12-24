import { Menu } from "@/core/ui/web/icons.tsx";
import { ComposerSkeleton } from "@/modules/chat/ui/web/composer/ComposerSkeleton.tsx";
import { Skeleton } from "@/core/ui/web/Skeleton.tsx";
import { MessageSkeleton } from "@/modules/chat/ui/web/messages/MessageSkeleton.tsx";

/**
 * Stand-in for the whole main pane while the workspace is still resolving which
 * chat to show. The transcript keeps its normal width and alignment while
 * the chat loads.
 *
 * The hamburger stays live where there is a sidebar to open; during boot there
 * is nothing behind it yet, so it renders as inert chrome.
 */
export function ChatSkeleton({ onHamburger }: { onHamburger?: () => void }) {
  return (
    <div className="codex-thread flex-1 h-full flex min-h-0 overflow-hidden bg-canvas">
      <div className="flex min-w-0 flex-1 flex-col">
        <header
          data-tauri-drag-region="deep"
          className="codex-header top-chrome mobile-fixed-header z-20 flex min-h-[3.25rem] flex-none items-center gap-2 px-4 pb-2 md:px-5"
        >
          {onHamburger ? (
            <button
              type="button"
              onClick={onHamburger}
              className="grid h-8 w-8 flex-none place-items-center rounded-control text-ink-300
                     transition-colors hover:bg-tint-strong hover:text-ink-50 md:hidden"
              aria-label="Open chats"
              title="Chats"
            >
              <Menu className="h-4 w-4" />
            </button>
          ) : (
            <div className="h-8 w-8 flex-none md:hidden" aria-hidden="true" />
          )}

          <div className="flex min-w-0 flex-1 items-center gap-1.5">
            <Skeleton className="hidden h-2.5 w-14 sm:block" />
            <span
              className="hidden flex-none text-[14px] text-ink-500 sm:block"
              aria-hidden="true"
            >
              /
            </span>
            <Skeleton className="h-2.5 w-28 max-w-[45%]" />
          </div>

          <Skeleton className="hidden h-3 w-24 md:block" />
        </header>
        <div className="relative min-h-0 flex-1">
          <MessageSkeleton />
        </div>
        <ComposerSkeleton />
      </div>
    </div>
  );
}
