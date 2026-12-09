import { Search } from "@/core/ui/icons.tsx";
import type { ComponentChildren } from "preact";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import type { ChatSearchHit } from "@/core/models/conversationSearch.ts";
import type { MessageSearch } from "@/modules/chat/hooks/useMessageSearch.ts";
import { SidebarMessageResults } from "@/modules/workspace/ui/sidebar/SidebarMessageResults.tsx";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { WorkspaceSidebarModel } from "@/modules/workspace/models/workspace.ts";
import { useId, useMemo, useState } from "preact/hooks";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { useProjectDragReorder } from "@/modules/workspace/hooks/useProjectDragReorder.ts";
import { ProjectGroup } from "@/modules/workspace/ui/sidebar/ProjectGroup.tsx";
import {
  SidebarEmptyState,
  SidebarNoMatches,
} from "@/modules/workspace/ui/sidebar/SidebarEmptyState.tsx";
import { SidebarSkeleton } from "@/modules/workspace/ui/sidebar/SidebarSkeleton.tsx";
import { SearchBar } from "@/modules/workspace/ui/search/SearchBar.tsx";
import { SearchResultRow } from "@/modules/workspace/ui/search/SearchResultRow.tsx";
import { UpdateNotice } from "@/modules/workspace/ui/sidebar/UpdateNotice.tsx";
import { AccountFooter } from "@/modules/workspace/ui/sidebar/AccountFooter.tsx";
import { ExtensionSlot } from "@/modules/applications/ui/ExtensionSlot.tsx";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { ChevronRight, Compose, Plus, X } from "@/core/ui/icons.tsx";
import { RecentChats } from "@/modules/workspace/ui/sidebar/RecentChats.tsx";
import { RunningChats } from "@/modules/workspace/ui/sidebar/RunningChats.tsx";

const ghostIconClass =
  "pressable h-8 w-8 flex-none grid place-items-center rounded-lg text-ink-300 " +
  "hover:bg-tint-strong hover:text-ink-50";

export function Sidebar({
  open,
  navigation,
  model,
  loading,
  search,
  collapsed,
  sidebarCollapsed,
  activeChatId,
  account,
  onClose,
  onOpenPalette,
  onNewProject,
  onNewChatInProject,
  onToggleProject,
  onSelectChat,
  messageSearch,
  chatTitle,
  onOpenMessage,
  onDeleteChat,
  onToggleChatUnread,
  onForkChat,
  onRenameChat,
  onReorderProjects,
  onOpenProjectContainers,
  onOpenSettings,
  updateTag,
  appUpdates,
  onOpenApplications,
  onOpenUpdates,
  onSignOut,
  onNewChat,
}: {
  open: boolean;
  navigation: ComponentChildren;
  model: WorkspaceSidebarModel;
  /** The first workspace snapshot has not landed yet. */
  loading: boolean;
  search: WorkspaceSearch;
  collapsed: Record<string, boolean>;
  sidebarCollapsed: boolean;
  activeChatId: string | null;
  account?: { email: string; authenticated: boolean };
  onClose: () => void;
  onOpenPalette: () => void;
  onNewProject: () => void;
  onNewChatInProject: (projectId?: string) => void;
  onToggleProject: (projectId: string) => void;
  onSelectChat: (chatId: string) => void;
  /** Messages matching the search query, across every chat. */
  messageSearch: MessageSearch;
  chatTitle: (chatId: string) => string;
  onOpenMessage: (hit: ChatSearchHit) => void;
  onDeleteChat: (chat: ChatMeta, event: Event) => void;
  onToggleChatUnread: (chat: ChatMeta, event: Event) => void;
  onForkChat: (chat: ChatMeta, event: Event) => void;
  onRenameChat: (chat: ChatMeta, title: string) => void;
  onReorderProjects: (projectIds: string[]) => void;
  onOpenProjectContainers: (projectId: string) => void;
  onOpenSettings?: () => void;
  updateTag: string | null;
  appUpdates?: number;
  onOpenApplications?: () => void;
  onOpenUpdates: () => void;
  onSignOut: () => void;
  /** Starts a chat in whichever project the user is working in. */
  onNewChat: () => void;
}) {
  const canCreateProject =
    useEffectivePermissions()["projects.project.create"] === true;
  const sidebarWidth = sidebarCollapsed
    ? "md:w-11 md:border-e-0"
    : "md:w-[328px]";
  const expandedOnly = sidebarCollapsed ? "md:hidden" : "";
  const searching = search.isSearching;
  const results = search.outcome.hits;
  // Reordering edits the project order, which only has meaning in the tree.
  const canReorderProjects = !searching && model.visibleProjects.length > 1;
  const drag = useProjectDragReorder({
    projectIds: model.visibleProjects.map((node) => node.project.id),
    enabled: canReorderProjects,
    onReorder: onReorderProjects,
  });

  const allChats = useMemo(
    () => [
      ...model.visibleProjects.flatMap((node) => node.chats),
      ...model.visibleLooseChats,
    ],
    [model],
  );
  const projectsById = useMemo(
    () =>
      new Map(
        model.visibleProjects.map((node) => [node.project.id, node.project]),
      ),
    [model],
  );
  const standaloneChats = model.visibleLooseChats;
  const [projectsExpanded, setProjectsExpanded] = useState(true);
  const projectsListId = useId();
  const activityChats = useMemo(
    () =>
      allChats
        .filter(
          (chat) =>
            chat.running ||
            (chat.id !== activeChatId &&
              (chat.lastMessageAt || 0) > (chat.lastReadAt || 0)),
        )
        .sort(
          (left, right) =>
            Number(!!right.running) - Number(!!left.running) ||
            right.lastMessageAt - left.lastMessageAt,
        ),
    [allChats, activeChatId],
  );

  return (
    <>
      <div
        class={`md:hidden fixed inset-0 z-30 bg-black/50 transition-opacity duration-200
                ${open ? "opacity-100 pointer-events-auto" : "opacity-0 pointer-events-none"}`}
        onClick={onClose}
      />
      <aside
        data-open={open ? "true" : "false"}
        data-collapsed={sidebarCollapsed ? "true" : "false"}
        class={`codex-sidebar drawer-panel mobile-sheet safe-top fixed md:relative z-40 inset-y-0 left-0 w-[min(92vw,380px)] ${sidebarWidth}
                ${open ? "translate-x-0" : "-translate-x-full"} md:translate-x-0
                bg-app flex flex-col ps-12 md:ps-11 shadow-modal md:shadow-none
                transition-[width,transform] duration-200 ease-out`}
      >
        {navigation}
        <header class={`px-2.5 pt-2.5 pb-1 ${expandedOnly}`}>
          <div class="flex min-h-9 items-center gap-1">
            <div
              class={`flex min-w-0 flex-1 items-center gap-2 pl-1.5 ${expandedOnly}`}
            >
              <img
                src="/brand-mark.png"
                alt=""
                aria-hidden="true"
                class="h-[22px] w-[22px] flex-none"
              />
              <span class="truncate text-[0.9375rem] font-semibold text-ink-50">
                Remote
              </span>
            </div>
            <div class={`flex items-center gap-1 ${expandedOnly}`}>
              <ExtensionSlot name={EXTENSION_SLOTS.sidebarHeaderActions} />
              <button
                type="button"
                onClick={onOpenPalette}
                class={ghostIconClass}
                aria-label="Quick search"
                title="Quick search (Ctrl/Cmd + P)"
              >
                <Search class="w-4 h-4" />
              </button>
            </div>
            <button
              type="button"
              onClick={onClose}
              class={`md:hidden ${ghostIconClass}`}
              aria-label="Close sidebar"
              title="Close"
            >
              <X class="w-4 h-4" />
            </button>
          </div>

          <div class={`mt-2.5 ${expandedOnly}`}>
            <div class="space-y-px">
              <button
                type="button"
                onClick={onNewChat}
                disabled={loading}
                class="sidebar-compose pressable"
              >
                <Compose
                  class="h-4 w-4 flex-none text-accent-blue"
                  aria-hidden="true"
                />
                New chat
              </button>
            </div>
            <SearchBar search={search} resultCount={results.length} />
          </div>
        </header>

        <div
          class={`flex min-h-0 flex-1 flex-col overflow-y-auto touch-scroll scrollbar-thin px-2.5 pb-3 ${expandedOnly}`}
        >
          {searching && (
            <div class="flex items-baseline justify-between gap-2 px-2 pb-1.5 pt-3">
              <span class="text-[11.5px] font-medium text-ink-400">
                Results
              </span>
              <span class="flex items-baseline gap-2">
                <span class="text-[11px] tabular-nums text-ink-400">
                  {results.length} of {model.totalChats}
                </span>
                <button
                  type="button"
                  onClick={search.clearAll}
                  class="rounded px-1 text-[11px] text-ink-400 transition-colors hover:text-ink-100"
                >
                  Clear
                </button>
              </span>
            </div>
          )}

          {!searching && !loading && (
            <RunningChats
              chats={activityChats}
              projects={projectsById}
              activeChatId={activeChatId}
              onSelectChat={onSelectChat}
            />
          )}

          {!searching && (
            <div class="sidebar-section-label flex items-center justify-between">
              <h2 class="min-w-0 flex-1">
                <button
                  type="button"
                  aria-expanded={projectsExpanded}
                  aria-controls={loading ? undefined : projectsListId}
                  onClick={() => setProjectsExpanded((expanded) => !expanded)}
                  class="flex min-h-8 w-full items-center gap-1.5 rounded-md text-start hover:text-ink-100 max-md:min-h-11"
                >
                  <ChevronRight
                    class={`h-3 w-3 flex-none ${projectsExpanded ? "rotate-90" : "rtl:rotate-180"}`}
                    aria-hidden="true"
                  />
                  <span>Projects</span>
                  {!loading && (
                    <span
                      class="rounded-md bg-tint-strong px-1.5 py-0.5 leading-none tabular-nums text-ink-300"
                      aria-label={`${model.totalProjects} projects`}
                    >
                      {model.totalProjects}
                    </span>
                  )}
                </button>
              </h2>
              {canCreateProject && (
                <button
                  type="button"
                  onClick={onNewProject}
                  aria-label="New project"
                  title="New project"
                  class="grid h-7 w-7 place-items-center rounded-lg bg-tint text-ink-300 hover:bg-tint-strong hover:text-ink-50 max-md:h-11 max-md:w-11"
                >
                  <Plus class="h-4 w-4" aria-hidden="true" />
                </button>
              )}
            </div>
          )}

          {loading && <SidebarSkeleton />}

          {!searching &&
            !loading &&
            model.totalProjects === 0 &&
            model.totalChats === 0 && (
              <SidebarEmptyState onNewProject={onNewProject} />
            )}

          {searching && search.loading && (
            <p role="status" class="px-2 py-2 text-xs text-ink-400">
              Searching chats…
            </p>
          )}
          {searching && search.error && (
            <p role="alert" class="px-2 py-2 text-xs text-accent-red">
              {search.error}
            </p>
          )}
          {searching &&
            !search.loading &&
            !search.error &&
            results.length === 0 &&
            !messageSearch.loading &&
            messageSearch.hits.length === 0 && <SidebarNoMatches />}

          {searching &&
            results.map((hit) => (
              <SearchResultRow
                key={hit.doc.chat.id}
                hit={hit}
                active={hit.doc.chat.id === activeChatId}
                reason={search.describeMatch(hit)}
                onSelect={() => onSelectChat(hit.doc.chat.id)}
              />
            ))}

          {searching && (
            <SidebarMessageResults
              messages={messageSearch}
              chatTitle={chatTitle}
              onOpen={onOpenMessage}
            />
          )}

          {!searching && !loading && (
            <div id={projectsListId} hidden={!projectsExpanded}>
              {model.visibleProjects.map((node) => (
                <ProjectGroup
                  key={node.project.id}
                  project={node.project}
                  chats={node.chats}
                  activeChatId={activeChatId}
                  collapsed={collapsed[node.project.id] === true}
                  onToggle={() => onToggleProject(node.project.id)}
                  onNewChat={() => onNewChatInProject(node.project.id)}
                  onOpenContainer={() =>
                    onOpenProjectContainers(node.project.id)
                  }
                  onSelectChat={onSelectChat}
                  onDeleteChat={onDeleteChat}
                  onToggleChatUnread={onToggleChatUnread}
                  onForkChat={onForkChat}
                  onRenameChat={onRenameChat}
                  draggable={canReorderProjects}
                  dragging={drag.isDragging(node.project.id)}
                  dropPosition={drag.dropPositionOf(node.project.id)}
                  {...drag.handlersFor(node.project.id)}
                />
              ))}
            </div>
          )}

          {!searching && standaloneChats.length > 0 && (
            <RecentChats
              chats={standaloneChats}
              activeChatId={activeChatId}
              onSelectChat={onSelectChat}
              onDeleteChat={onDeleteChat}
              onToggleChatUnread={onToggleChatUnread}
              onForkChat={onForkChat}
              onRenameChat={onRenameChat}
            />
          )}
        </div>

        {account?.authenticated && !!appUpdates && onOpenApplications && (
          <UpdateNotice
            tag={String(appUpdates)}
            applications
            collapsed={sidebarCollapsed}
            onOpen={onOpenApplications}
          />
        )}
        {account?.authenticated && updateTag && (
          <div class={expandedOnly}>
            <UpdateNotice
              tag={updateTag}
              collapsed={false}
              onOpen={onOpenUpdates}
            />
          </div>
        )}

        {account?.authenticated && (
          <div class={expandedOnly}>
            <AccountFooter
              email={account.email}
              onOpenSettings={onOpenSettings}
              onSignOut={onSignOut}
            />
          </div>
        )}
      </aside>
    </>
  );
}
