import {
  CalendarClock,
  Code,
  Folder,
  Menu,
  Monitor,
  Terminal,
} from "@/core/ui/icons.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";
import { MessageSkeleton } from "@/modules/chat/ui/messages/MessageSkeleton.tsx";

const HEADER_ACTIONS = [Code, Terminal, Folder, CalendarClock, Monitor];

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
    <div class="codex-thread flex-1 h-full flex min-h-0 overflow-hidden bg-canvas">
      <div class="flex min-w-0 flex-1 flex-col">
        <header class="codex-header top-chrome z-20 flex min-h-[3.25rem] flex-none items-center gap-2 px-4 pb-2 md:px-5">
          {onHamburger ? (
            <button
              type="button"
              onClick={onHamburger}
              class="grid h-8 w-8 flex-none place-items-center rounded-control text-ink-300
                     transition-colors hover:bg-tint-strong hover:text-ink-50 md:hidden"
              aria-label="Open chats"
              title="Chats"
            >
              <Menu class="h-4 w-4" />
            </button>
          ) : (
            <div class="h-8 w-8 flex-none md:hidden" aria-hidden="true" />
          )}

          {/* The breadcrumb keeps its real spine — project, chevron, title,
              status dot — with only the two names left to arrive. */}
          <div class="flex min-w-0 flex-1 items-center gap-1.5">
            <Skeleton class="hidden h-2.5 w-14 sm:block" />
            <span
              class="hidden flex-none text-[14px] text-ink-500 sm:block"
              aria-hidden="true"
            >
              /
            </span>
            <Skeleton class="h-2.5 w-28 max-w-[45%]" />
          </div>

          <div
            class="hidden flex-none items-center gap-0.5 md:flex"
            aria-hidden="true"
          >
            {HEADER_ACTIONS.map((Icon, index) => (
              <span
                key={index}
                class="grid h-8 w-8 place-items-center text-ink-500"
              >
                <Icon class="h-4 w-4" />
              </span>
            ))}
          </div>
        </header>

        {/* Top-anchored: the transcript fills downward from the header the way
            a thread opened at its first message does. */}
        <div class="relative flex min-h-0 flex-1 flex-col overflow-hidden px-4 pb-6 pt-5 sm:px-6 md:px-8 md:pt-8">
          <div class="mx-auto w-full max-w-[48rem]">
            <MessageSkeleton />
          </div>
        </div>
      </div>
    </div>
  );
}
