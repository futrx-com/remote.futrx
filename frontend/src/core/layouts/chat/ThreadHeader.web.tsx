import type { ChatFind } from "@/modules/chat/hooks/useChatFind.web.ts";
import { type ReactNode } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { Menu, Search } from "@/core/ui/web/icons.tsx";
import { ProjectIcon } from "@/core/ui/web/ProjectIcon.tsx";
import { ProjectStatusDot } from "@/modules/projects/ui/web/ProjectStatusDot.tsx";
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
  actions?: ReactNode;
  onHamburger: () => void;
}) {
  return (
    <header
      data-tauri-drag-region="deep"
      className="codex-header top-chrome mobile-fixed-header z-20 flex min-h-[3.25rem] flex-none items-center gap-2 px-4 pb-2 md:px-5"
    >
      <button
        type="button"
        onClick={onHamburger}
        className="pressable grid h-8 w-8 flex-none place-items-center rounded-lg text-ink-300
               hover:bg-tint-strong hover:text-ink-50 md:hidden"
        aria-label="Open chats"
        title="Chats"
      >
        <Menu className="h-4 w-4" />
      </button>

      {/* Breadcrumb: where you are, then what you are looking at. */}
      <div className="codex-thread-heading flex min-w-0 flex-1 items-center gap-2">
        {projectName && chat.projectId && (
          <>
            <ProjectIcon />
            <span className="hidden max-w-[12rem] truncate text-[14px] text-ink-400 sm:block">
              {projectName}
            </span>
            {/* A running container is the norm; only a problem earns a mark. */}
            {projectStatus && projectStatus !== "running" && (
              <ProjectStatusDot status={projectStatus} />
            )}
            <span
              className="mx-1 hidden flex-none text-[14px] text-ink-400 sm:block"
              aria-hidden="true"
            >
              /
            </span>
          </>
        )}
        <h1
          dir="auto"
          className="min-w-0 truncate text-[14px] font-medium text-ink-50"
        >
          {chat.title || "Untitled chat"}
        </h1>
      </div>

      <button
        type="button"
        aria-label="Find in chat"
        aria-expanded={find.open}
        title="Find in chat"
        onClick={(event) =>
          find.open ? find.close() : find.show(event.currentTarget)
        }
        className="grid h-11 w-11 flex-none place-items-center rounded-control text-ink-300 transition-colors active:bg-tint-strong active:text-ink-50 [@media(hover:hover)_and_(pointer:fine)]:hover:bg-tint-strong [@media(hover:hover)_and_(pointer:fine)]:hover:text-ink-50 md:hidden"
      >
        <Search aria-hidden="true" className="h-4 w-4" />
      </button>

      {actions && (
        <div className="hidden flex-none items-center md:flex">{actions}</div>
      )}
    </header>
  );
}
