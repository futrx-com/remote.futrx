import type { ChatFind } from "@/modules/chat/hooks/useChatFind.ts";
import type { ComponentChildren } from "preact";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { Menu, Search } from "@/core/ui/icons.tsx";
import { ProjectBadge } from "@/modules/projects/ui/ProjectBadge.tsx";
import { ProjectStatusDot } from "@/modules/projects/ui/ProjectStatusDot.tsx";
import type { ProjectStatus } from "@/modules/projects/models/project.ts";

export function ThreadHeader({
  chat,
  find,
  projectName,
  projectStatus,
  actions,
  onHamburger,
}: {
  chat: ChatMeta;
  find: Pick<ChatFind, "open" | "show" | "close">;
  projectName?: string;
  projectStatus?: ProjectStatus;
  actions?: ComponentChildren;
  onHamburger: () => void;
}) {
  return (
    <header class="codex-header top-chrome z-20 flex min-h-[3.25rem] flex-none items-center gap-2 px-4 pb-2 md:px-5">
      <button
        type="button"
        onClick={onHamburger}
        class="pressable grid h-8 w-8 flex-none place-items-center rounded-lg text-ink-300
               hover:bg-tint-strong hover:text-ink-50 md:hidden"
        aria-label="Open chats"
        title="Chats"
      >
        <Menu class="h-4 w-4" />
      </button>

      {/* Breadcrumb: where you are, then what you are looking at. */}
      <div class="codex-thread-heading flex min-w-0 flex-1 items-center gap-2">
        {projectName && chat.projectId && (
          <>
            <ProjectBadge
              id={chat.projectId}
              name={projectName}
              class="!h-[1.125rem] !w-[1.125rem] !rounded-[0.3125rem] !text-[8.5px]"
            />
            <span class="hidden max-w-[12rem] truncate text-[14px] text-ink-400 sm:block">
              {projectName}
            </span>
            {/* A running container is the norm; only a problem earns a mark. */}
            {projectStatus && projectStatus !== "running" && (
              <ProjectStatusDot status={projectStatus} />
            )}
            <span
              class="mx-1 hidden flex-none text-[14px] text-ink-400 sm:block"
              aria-hidden="true"
            >
              /
            </span>
          </>
        )}
        <h1
          dir="auto"
          class="min-w-0 truncate text-[14px] font-medium text-ink-50"
        >
          {chat.title || "Untitled chat"}
        </h1>
      </div>

      <button
        type="button"
        aria-label="Find in chat"
        aria-keyshortcuts="Control+f Meta+f"
        aria-expanded={find.open}
        title="Find in chat (Ctrl/⌘+F)"
        onClick={(event) =>
          find.open ? find.close() : find.show(event.currentTarget)
        }
        class="grid h-11 w-11 flex-none place-items-center rounded-control text-ink-300
               transition-colors hover:bg-tint-strong hover:text-ink-50 md:h-8 md:w-8"
      >
        <Search aria-hidden="true" class="h-4 w-4" />
      </button>

      {actions && (
        <div class="hidden flex-none items-center md:flex">{actions}</div>
      )}
    </header>
  );
}
