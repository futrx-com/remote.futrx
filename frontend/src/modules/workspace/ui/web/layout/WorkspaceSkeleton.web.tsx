import { useSidebarCollapsedPreference } from "@/modules/workspace/hooks/web/useSidebarCollapsedPreference.web.ts";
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
            class={`codex-sidebar safe-top hidden md:flex flex-col bg-sidebar
                  ${collapsed ? "md:w-11" : "md:w-[292px]"}`}
          >
            <header class={`px-3 pt-3 ${collapsed ? "md:px-1.5" : ""}`}>
              <div
                class={`flex min-h-9 items-center gap-1 ${collapsed ? "md:justify-center" : ""}`}
              >
                <div
                  class={`flex flex-1 min-w-0 items-center gap-2.5 ps-2.5 ${collapsed ? "hidden" : ""}`}
                >
                  <img
                    src="/brand-mark.png"
                    alt=""
                    aria-hidden="true"
                    class="size-6 flex-none"
                  />
                  <span class="truncate text-[17px] tracking-tight font-semibold text-ink-50">
                    Remote
                  </span>
                </div>
                <span
                  class="grid h-8 w-8 flex-none place-items-center text-ink-500"
                  aria-hidden="true"
                >
                  <PanelLeft class="h-4 w-4" />
                </span>
              </div>

              {!collapsed && (
                <div class="mt-4 space-y-0.5 text-ink-300" aria-hidden="true">
                  <div class="flex h-9 items-center gap-3 px-2.5 text-sm font-semibold">
                    <Compose class="size-[18px]" />
                    New chat
                  </div>
                  <div class="py-1.5">
                    <div class="flex h-10 items-center gap-2.5 rounded-xl border border-line-strong bg-canvas ps-2.5 pe-3 text-sm">
                      <Search class="size-[17px]" />
                      <span class="flex-1">Search</span>
                      <span class="h-4 w-px bg-line-strong" />
                      <SlidersHorizontal class="size-4" />
                    </div>
                  </div>
                  <div class="flex h-9 items-center px-2.5">
                    <Skeleton class="h-2.5 w-28" />
                  </div>
                  <div class="border-t border-line px-2 pt-5 text-xs font-semibold">
                    Projects
                  </div>
                </div>
              )}
            </header>

            {!collapsed && (
              <>
                <div class="flex-1 min-h-0 overflow-hidden px-2.5 pb-3 pt-3">
                  <SidebarSkeleton />
                </div>

                <footer class="safe-bottom-control flex items-center gap-2 border-t border-line px-3 pt-2.5">
                  <Skeleton class="h-7 w-7 flex-none rounded-full" />
                  <Skeleton class="h-2.5 w-[52%]" />
                  <div class="flex-1" />
                  <ChevronDown
                    class="size-3.5 rotate-180 text-ink-300"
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
