import { useSidebarCollapsedPreference } from "@/modules/workspace/hooks/useSidebarCollapsedPreference.ts";
import { ChatSkeleton } from "@/modules/chat/ui/web/ChatSkeleton.web.tsx";
import {
  Compose,
  ChevronDown,
  PanelLeft,
  Search,
  SlidersHorizontal,
} from "@/core/ui/web/icons.web.tsx";
import { Skeleton } from "@/core/ui/web/Skeleton.web.tsx";
import { SidebarSkeleton } from "@/modules/workspace/ui/web/sidebar/SidebarSkeleton.web.tsx";
import { AppShell } from "@/modules/workspace/ui/web/layout/AppShell.web.tsx";

/**
 * The whole workspace in outline, for the stretch before WorkspaceProvider can
 * mount at all — the provider-auth check and the lazy route chunk. It cannot
 * read workspace state, so the sidebar chrome is drawn here rather than reused
 * from Sidebar; the collapse preference is read straight from storage so the
 * pane does not resize the moment the real sidebar takes over.
 *
 * Chrome that owes nothing to the network — the wordmark, the search field, the
 * header and footer controls — is drawn for real and dimmed. Only what is
 * genuinely waiting on data becomes a placeholder.
 */
export function WorkspaceSkeleton() {
  const collapsed = useSidebarCollapsedPreference();

  // Settings has its own sidebar; the chat one never appears there.
  const settings = /^\/(projects\/[^/]+\/)?settings/.test(
    window.location.pathname,
  );

  return (
    <AppShell
      sidebar={
        !settings && (
          <aside
            data-collapsed={collapsed ? "true" : "false"}
            className={`codex-sidebar safe-top hidden md:flex flex-col bg-sidebar
                  ${collapsed ? "md:w-11" : "md:w-[292px]"}`}
          >
            <header className={`px-3 pt-3 ${collapsed ? "md:px-1.5" : ""}`}>
              <div
                className={`flex min-h-9 items-center gap-1 ${collapsed ? "md:justify-center" : ""}`}
              >
                <div
                  className={`flex flex-1 min-w-0 items-center gap-2.5 ps-2.5 ${collapsed ? "hidden" : ""}`}
                >
                  <img
                    src="/brand-mark.png"
                    alt=""
                    aria-hidden="true"
                    className="size-6 flex-none"
                  />
                  <span className="truncate text-[17px] tracking-tight font-semibold text-ink-50">
                    Remote
                  </span>
                </div>
                <span
                  className="grid h-8 w-8 flex-none place-items-center text-ink-500"
                  aria-hidden="true"
                >
                  <PanelLeft className="h-4 w-4" />
                </span>
              </div>

              {!collapsed && (
                <div
                  className="mt-4 space-y-0.5 text-ink-300"
                  aria-hidden="true"
                >
                  <div className="flex h-9 items-center gap-3 px-2.5 text-sm font-semibold">
                    <Compose className="size-[18px]" />
                    New chat
                  </div>
                  <div className="py-1.5">
                    <div className="flex h-10 items-center gap-2.5 rounded-xl border border-line-strong bg-canvas ps-2.5 pe-3 text-sm">
                      <Search className="size-[17px]" />
                      <span className="flex-1">Search</span>
                      <span className="h-4 w-px bg-line-strong" />
                      <SlidersHorizontal className="size-4" />
                    </div>
                  </div>
                  <div className="flex h-9 items-center px-2.5">
                    <Skeleton className="h-2.5 w-28" />
                  </div>
                  <div className="border-t border-line px-2 pt-5 text-xs font-semibold">
                    Projects
                  </div>
                </div>
              )}
            </header>

            {!collapsed && (
              <>
                <div className="flex-1 min-h-0 overflow-hidden px-2.5 pb-3 pt-3">
                  <SidebarSkeleton />
                </div>

                <footer className="safe-bottom-control flex items-center gap-2 border-t border-line px-3 pt-2.5">
                  <Skeleton className="h-7 w-7 flex-none rounded-full" />
                  <Skeleton className="h-2.5 w-[52%]" />
                  <div className="flex-1" />
                  <ChevronDown
                    className="size-3.5 rotate-180 text-ink-300"
                    aria-hidden="true"
                  />
                </footer>
              </>
            )}
          </aside>
        )
      }
    >
      <ChatSkeleton />
    </AppShell>
  );
}
