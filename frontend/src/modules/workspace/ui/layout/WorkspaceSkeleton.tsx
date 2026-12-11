import { useSidebarCollapsedPreference } from "@/modules/workspace/hooks/useSidebarCollapsedPreference.ts";
import { ChatSkeleton } from "@/modules/chat/ui/ChatSkeleton.tsx";
import {
  Compose,
  LogOut,
  PanelLeft,
  Search,
  Settings,
} from "@/core/ui/icons.tsx";
import { Skeleton } from "@/core/ui/Skeleton.tsx";
import { SidebarSkeleton } from "@/modules/workspace/ui/sidebar/SidebarSkeleton.tsx";
import { AppShell } from "@/modules/workspace/ui/layout/AppShell.tsx";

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
                  ${collapsed ? "md:w-[60px]" : "md:w-[284px]"}`}
          >
            <header class={`px-2.5 pt-2.5 pb-1 ${collapsed ? "md:px-2" : ""}`}>
              <div
                class={`flex min-h-9 items-center gap-1 ${collapsed ? "md:justify-center" : ""}`}
              >
                <div
                  class={`flex flex-1 min-w-0 items-center gap-2 pl-1.5 ${collapsed ? "hidden" : ""}`}
                >
                  <img
                    src="/brand-mark.png"
                    alt=""
                    aria-hidden="true"
                    class="h-[22px] w-[22px] flex-none"
                  />
                  <span class="truncate text-[14px] font-semibold text-ink-50">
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
                <div class="mt-2.5" aria-hidden="true">
                  <Skeleton class="h-8 w-full !rounded-lg" />
                  <div class="mt-2.5 flex h-9 items-center gap-2.5 px-2.5 text-ink-500">
                    <Compose class="h-4 w-4 flex-none" />
                    <span class="text-[13.5px]">New chat</span>
                  </div>
                  <div class="mt-2 flex h-9 items-center gap-2.5 rounded-[0.625rem] bg-tint px-2.5">
                    <Search class="h-3.5 w-3.5 flex-none text-ink-500" />
                    <span class="text-[13px] text-ink-500">Search</span>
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
                  <span
                    class="grid h-8 w-8 flex-none place-items-center text-ink-500"
                    aria-hidden="true"
                  >
                    <Settings class="h-4 w-4" />
                  </span>
                  <span
                    class="grid h-8 w-8 flex-none place-items-center text-ink-500"
                    aria-hidden="true"
                  >
                    <LogOut class="h-4 w-4" />
                  </span>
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
